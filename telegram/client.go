// Package telegram is a client for the Telegram Bot API.
//
// It sends text messages with a parse mode and inline keyboards, photos and
// documents, calls getMe and any other Bot API method. It depends only on the
// standard library. Typical use:
//
//	client, err := telegram.New(telegram.DefaultConfig(os.Getenv("TELEGRAM_BOT_TOKEN")))
//	sent, err := client.SendMessage(ctx, "@mychannel",
//		telegram.NewMessage("<b>Build finished</b>").HTML().WithButton("Open", "https://example.com"))
//
// Telegram refusals are returned as *APIError; local problems wrap exported
// sentinel errors. Both report Permanent() for retry decisions.
package telegram

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	maxResponseBytes = 1 << 20
	redacted         = "[REDACTED]"
	unknownAPIError  = "Unknown Telegram API error"
)

// Client talks to the Telegram Bot API. It is safe for concurrent use.
type Client struct {
	cfg     Config
	baseURL string
	http    *http.Client
	logger  *slog.Logger
}

// Option customizes a Client.
type Option func(*Client)

// WithHTTPClient sets the HTTP client. Config.Timeout, ConnectTimeout and
// Proxy then have no effect.
func WithHTTPClient(c *http.Client) Option {
	return func(client *Client) { client.http = c }
}

// WithBaseURL overrides the API server (DefaultBaseURL), for proxies, local
// Bot API servers and tests. Without the token: a trailing slash and the
// legacy "/bot" suffix are ignored, so both "https://api.telegram.org" and
// "https://api.telegram.org/bot" work. Empty means the public server.
func WithBaseURL(baseURL string) Option {
	return func(client *Client) { client.baseURL = baseURL }
}

// WithLogger makes the client log one debug line per sent message. Message
// texts and the token are never logged.
func WithLogger(l *slog.Logger) Option {
	return func(client *Client) { client.logger = l }
}

// New builds a client. A bad config or option returns an error wrapping ErrInvalidConfig.
func New(cfg Config, opts ...Option) (*Client, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	if cfg.ParseMode != "" {
		cfg.ParseMode, _ = ParseModeFrom(string(cfg.ParseMode))
	}

	c := &Client{cfg: cfg, baseURL: DefaultBaseURL}
	for _, opt := range opts {
		opt(c)
	}

	c.baseURL = normalizeBaseURL(c.baseURL)
	if u, err := url.Parse(c.baseURL); err != nil || u.Scheme == "" || u.Host == "" {
		return nil, fmt.Errorf("%w: invalid base URL", ErrInvalidConfig)
	}

	if c.http == nil {
		c.http = newHTTPClient(cfg)
	}

	return c, nil
}

// normalizeBaseURL accepts the server root, the root with trailing slashes,
// the legacy ".../bot" form and a custom server; empty means the public server.
func normalizeBaseURL(base string) string {
	base = strings.TrimRight(strings.TrimSpace(base), "/")
	base = strings.TrimRight(strings.TrimSuffix(base, "/bot"), "/")
	if base == "" {
		return DefaultBaseURL
	}

	return base
}

func newHTTPClient(cfg Config) *http.Client {
	timeout, connect := cfg.Timeout, cfg.ConnectTimeout
	if timeout == 0 {
		timeout = 30 * time.Second
	}
	if connect == 0 {
		connect = 10 * time.Second
	}

	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.DialContext = (&net.Dialer{Timeout: connect, KeepAlive: 30 * time.Second}).DialContext
	if cfg.Proxy != "" {
		// Validated in Config.Validate.
		proxy, _ := url.Parse(cfg.Proxy)
		transport.Proxy = http.ProxyURL(proxy)
	}

	return &http.Client{Timeout: timeout, Transport: transport}
}

// Config returns the settings the client was built with.
func (c *Client) Config() Config { return c.cfg }

// SentMessage is the Message object Telegram returns for an accepted send.
type SentMessage struct {
	// MessageID is the id of the new message in its chat.
	MessageID int64 `json:"message_id"`
	// ChatID is the numeric id of the chat the message went to.
	ChatID int64 `json:"chat_id"`
	// Raw is the whole result object.
	Raw json.RawMessage `json:"raw"`
}

// BotInfo is the bot user object returned by getMe.
type BotInfo struct {
	// ID is the bot's user id.
	ID int64 `json:"id"`
	// IsBot is always true for a bot.
	IsBot bool `json:"is_bot"`
	// FirstName is the bot's display name.
	FirstName string `json:"first_name"`
	// Username is the bot's username without the @.
	Username string `json:"username,omitempty"`
	// Raw is the whole result object, with every other field Telegram returned.
	Raw json.RawMessage `json:"raw"`
}

// SendText sends plain text to chat. The configured defaults apply.
func (c *Client) SendText(ctx context.Context, chat, text string) (*SentMessage, error) {
	return c.SendMessage(ctx, chat, NewMessage(text))
}

// SendMessage sends msg to chat, a numeric id or @channelname. msg.To is
// ignored; use Deliver to let it pick the recipient. Configured defaults
// (parse mode, link previews, silent delivery) apply to what the message did not set itself.
func (c *Client) SendMessage(ctx context.Context, chat string, msg Message) (*SentMessage, error) {
	if strings.TrimSpace(chat) == "" {
		return nil, ErrMissingChatID
	}
	if err := msg.Validate(); err != nil {
		return nil, err
	}

	payload := msg.Payload()
	payload["chat_id"] = chatValue(chat)
	if _, ok := payload["parse_mode"]; !ok && c.cfg.ParseMode != "" {
		payload["parse_mode"] = string(c.cfg.ParseMode)
	}
	if _, ok := payload["disable_web_page_preview"]; !ok && c.cfg.DisablePreview {
		payload["disable_web_page_preview"] = true
	}
	if _, ok := payload["disable_notification"]; !ok && c.cfg.DisableNotification {
		payload["disable_notification"] = true
	}

	c.debug(ctx, "sending message", "chat_id", chat, "chars", len([]rune(msg.Text)))

	return c.sent(c.Request(ctx, "sendMessage", payload))
}

// ResolveChatID picks the recipient the way the notification channel does:
// the message's own To, else route, else Config.ChatID. It returns
// ErrMissingChatID when none is set.
func (c *Client) ResolveChatID(route string, msg Message) (string, error) {
	for _, chat := range []string{msg.To, route, c.cfg.ChatID} {
		if chat = strings.TrimSpace(chat); chat != "" {
			return chat, nil
		}
	}

	return "", ErrMissingChatID
}

// Deliver resolves the recipient with ResolveChatID and sends msg.
func (c *Client) Deliver(ctx context.Context, route string, msg Message) (*SentMessage, error) {
	chat, err := c.ResolveChatID(route, msg)
	if err != nil {
		return nil, err
	}

	return c.SendMessage(ctx, chat, msg)
}

// SendPhoto sends a photo by URL or file_id. Message defaults do not apply to media.
func (c *Client) SendPhoto(ctx context.Context, chat, photo string) (*SentMessage, error) {
	return c.SendPhotoWith(ctx, chat, photo, nil)
}

// SendPhotoWith sends a photo with extra parameters such as caption or
// parse_mode. Entries in extras override the base parameters.
func (c *Client) SendPhotoWith(ctx context.Context, chat, photo string, extras map[string]any) (*SentMessage, error) {
	return c.sendMedia(ctx, "sendPhoto", "photo", chat, photo, extras)
}

// SendDocument sends a document by URL or file_id.
func (c *Client) SendDocument(ctx context.Context, chat, document string) (*SentMessage, error) {
	return c.SendDocumentWith(ctx, chat, document, nil)
}

// SendDocumentWith sends a document with extra parameters such as caption.
func (c *Client) SendDocumentWith(ctx context.Context, chat, document string, extras map[string]any) (*SentMessage, error) {
	return c.sendMedia(ctx, "sendDocument", "document", chat, document, extras)
}

func (c *Client) sendMedia(ctx context.Context, method, field, chat, media string, extras map[string]any) (*SentMessage, error) {
	if strings.TrimSpace(chat) == "" {
		return nil, ErrMissingChatID
	}
	if strings.TrimSpace(media) == "" {
		return nil, ErrMissingMedia
	}

	params := map[string]any{"chat_id": chatValue(chat), field: media}
	for k, v := range extras {
		params[k] = v
	}

	return c.sent(c.Request(ctx, method, params))
}

// GetMe returns basic information about the bot (getMe).
func (c *Client) GetMe(ctx context.Context) (*BotInfo, error) {
	result, err := c.Request(ctx, "getMe", nil)
	if err != nil {
		return nil, err
	}

	info := &BotInfo{Raw: result}
	if err := json.Unmarshal(result, info); err != nil {
		return nil, &APIError{Method: "getMe", Description: "Unexpected getMe result: " + c.redact(err.Error())}
	}
	info.Raw = result

	return info, nil
}

// Request calls any Bot API method with a JSON body (params may be nil) and
// returns the result field of the answer, or the whole body when there is
// none. HTTP 429 answers are retried up to Config.RetryTimes, waiting
// retry_after seconds when Telegram sends it, otherwise Config.RetrySleep.
// The wait ends early when ctx is done. Use RequestRaw to get the whole
// answer, including a failure's parameters.
func (c *Client) Request(ctx context.Context, method string, params any) (json.RawMessage, error) {
	resp, err := c.RequestRaw(ctx, method, params)
	if err != nil {
		return nil, err
	}
	if err := resp.Err(); err != nil {
		return nil, err
	}

	return resp.resultOrBody(), nil
}

// RequestRaw is Request that returns the whole Bot API answer instead of only
// its result. An answer with ok false is not an error here: it comes back as
// (response, nil), and response.Err() turns it into the *APIError that Request
// would return. The error is non-nil only when there is no token, the request
// could not be made or read, or the HTTP answer is not an envelope (not a JSON
// object, or no boolean ok); that last case is an *APIError carrying the HTTP
// status. HTTP 429 answers are retried exactly as Request does; when the
// retries run out the last answer is returned. The bot token is removed from
// Description and from error texts.
func (c *Client) RequestRaw(ctx context.Context, method string, params any) (*APIResponse, error) {
	if strings.TrimSpace(c.cfg.Token) == "" {
		return nil, fmt.Errorf("%w: %w", ErrInvalidConfig, ErrMissingToken)
	}
	if strings.TrimSpace(method) == "" {
		return nil, ErrMissingMethod
	}
	if params == nil {
		params = struct{}{}
	}
	payload, err := json.Marshal(params)
	if err != nil {
		return nil, fmt.Errorf("telegram: encoding request: %w", err)
	}

	for attempt := 0; ; attempt++ {
		resp, err := c.do(ctx, method, payload)

		var failure *APIError
		switch {
		case err != nil:
			if !errors.As(err, &failure) {
				return nil, err
			}
		case resp.succeeded():
			return resp, nil
		default:
			failure = resp.apiError()
		}

		if failure.IsRateLimit() && attempt < c.cfg.RetryTimes {
			wait := c.cfg.RetrySleep
			if d, ok := resp.RetryAfter(); ok {
				wait = d
			}
			c.debug(ctx, "rate limited, retrying", "attempt", attempt, "wait", wait)
			if err := sleep(ctx, wait); err != nil {
				return nil, err
			}

			continue
		}

		if err != nil {
			return nil, err
		}

		return resp, nil
	}
}

// do makes one HTTP call. A body that is not an envelope is an *APIError.
func (c *Client) do(ctx context.Context, method string, payload []byte) (*APIResponse, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint(method), bytes.NewReader(payload))
	if err != nil {
		return nil, fmt.Errorf("%w: %s", ErrInvalidConfig, c.redact(err.Error()))
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	httpResp, err := c.http.Do(req)
	if err != nil {
		// The *url.Error repeats the URL, which holds the token; keep only the cause.
		var urlErr *url.Error
		if errors.As(err, &urlErr) {
			err = urlErr.Err
		}
		if msg := err.Error(); strings.Contains(msg, c.cfg.Token) {
			err = errors.New(c.redact(msg))
		}

		return nil, fmt.Errorf("telegram: request failed: %w", err)
	}
	defer httpResp.Body.Close()

	data, err := io.ReadAll(io.LimitReader(httpResp.Body, maxResponseBytes))
	if err != nil {
		return nil, fmt.Errorf("telegram: reading response: %w", err)
	}

	resp := &APIResponse{Status: httpResp.StatusCode, method: method}
	if json.Unmarshal(data, resp) != nil {
		return nil, &APIError{
			Method:      method,
			Code:        httpResp.StatusCode,
			Description: unknownAPIError,
			HTTPStatus:  httpResp.StatusCode,
		}
	}
	resp.Description = c.redact(resp.Description)
	resp.body = json.RawMessage(data)

	return resp, nil
}

func (c *Client) sent(result json.RawMessage, err error) (*SentMessage, error) {
	if err != nil {
		return nil, err
	}

	var m struct {
		MessageID int64 `json:"message_id"`
		Chat      struct {
			ID int64 `json:"id"`
		} `json:"chat"`
	}
	_ = json.Unmarshal(result, &m)

	return &SentMessage{MessageID: m.MessageID, ChatID: m.Chat.ID, Raw: result}, nil
}

// endpoint is <server>/bot<TOKEN>/<method>. It contains the bot token, so it is never logged.
func (c *Client) endpoint(method string) string {
	return c.baseURL + "/bot" + c.cfg.Token + "/" + method
}

// redact removes the bot token, raw or percent-encoded, from text that may end up in an error.
func (c *Client) redact(text string) string {
	if c.cfg.Token == "" {
		return text
	}

	return strings.NewReplacer(c.cfg.Token, redacted, url.PathEscape(c.cfg.Token), redacted, url.QueryEscape(c.cfg.Token), redacted).Replace(text)
}

func (c *Client) debug(ctx context.Context, msg string, args ...any) {
	if c.logger != nil {
		c.logger.DebugContext(ctx, "[telegram] "+msg, args...)
	}
}

// sleep waits for d or until ctx is done.
func sleep(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err()
	}
	t := time.NewTimer(d)
	defer t.Stop()

	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}
