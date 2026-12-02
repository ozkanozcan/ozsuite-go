// Package whatsapp is a client for the WhatsApp Business Cloud API (Meta Graph API).
//
// It sends text, approved template, image, document, audio and video
// messages. It depends only on the standard library. Typical use:
//
//	client, err := whatsapp.New(whatsapp.Config{PhoneNumberID: "...", AccessToken: "..."})
//	receipt, err := client.SendText(ctx, "+905551234567", "Hello World!")
//
// Meta refusals are returned as *APIError; local problems wrap exported
// sentinel errors. Both report Permanent() for retry decisions.
package whatsapp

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

const maxResponseBytes = 1 << 20

// Client talks to the WhatsApp Business Cloud API. It is safe for concurrent use.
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

// WithBaseURL overrides the Graph API base URL (DefaultBaseURL), with version
// and without the phone number id, for proxies, newer versions and tests.
func WithBaseURL(baseURL string) Option {
	return func(client *Client) { client.baseURL = baseURL }
}

// WithLogger makes the client log one debug line per send. Message texts and
// the access token are never logged.
func WithLogger(l *slog.Logger) Option {
	return func(client *Client) { client.logger = l }
}

// New builds a client. A bad config or option returns an error wrapping ErrInvalidConfig.
func New(cfg Config, opts ...Option) (*Client, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}

	c := &Client{cfg: cfg, baseURL: DefaultBaseURL}
	for _, opt := range opts {
		opt(c)
	}

	c.baseURL = strings.TrimRight(c.baseURL, "/")
	if u, err := url.Parse(c.baseURL); err != nil || u.Scheme == "" || u.Host == "" {
		return nil, fmt.Errorf("%w: invalid base URL %q", ErrInvalidConfig, c.baseURL)
	}

	if c.http == nil {
		c.http = newHTTPClient(cfg)
	}

	return c, nil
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

// SendReceipt is Meta's answer to an accepted message.
type SendReceipt struct {
	// MessageID is messages[0].id, for example "wamid.HBgM...".
	MessageID string `json:"message_id"`
	// Raw is Meta's full JSON answer.
	Raw json.RawMessage `json:"raw"`
}

// Send sends msg to msg.To. Use Deliver to resolve the recipient from a route
// and Config.To as well.
func (c *Client) Send(ctx context.Context, msg Message) (*SendReceipt, error) {
	to := strings.TrimSpace(msg.To)
	if to == "" {
		return nil, ErrMissingRecipient
	}
	if err := msg.Validate(); err != nil {
		return nil, err
	}

	return c.postMessage(ctx, msg.payload(to), kindOf(msg))
}

// Deliver resolves the recipient the way the notification channel does and
// sends: the message's own To, else route (when not blank), else Config.To.
// It returns ErrMissingRecipient when none is set.
func (c *Client) Deliver(ctx context.Context, route string, msg Message) (*SendReceipt, error) {
	to := c.ResolveRecipient(route, msg)
	if to == "" {
		return nil, ErrMissingRecipient
	}
	msg.To = to

	return c.Send(ctx, msg)
}

// ResolveRecipient returns the message's To, else route, else Config.To, each
// trimmed, skipping blank values. It returns "" when none is usable.
func (c *Client) ResolveRecipient(route string, msg Message) string {
	for _, candidate := range []string{msg.To, route, c.cfg.To} {
		if trimmed := strings.TrimSpace(candidate); trimmed != "" {
			return trimmed
		}
	}

	return ""
}

// SendText sends a plain text message without a link preview.
func (c *Client) SendText(ctx context.Context, to, text string) (*SendReceipt, error) {
	return c.Send(ctx, Message{Text: text, To: to, NoPreview: true})
}

// SendTemplate sends an approved template message.
func (c *Client) SendTemplate(ctx context.Context, to, name, language string, components ...Component) (*SendReceipt, error) {
	msg := NewTemplateMessage(name, language, components...)
	msg.To = to

	return c.Send(ctx, msg)
}

// SendImage sends an image by public HTTPS URL, with an optional caption.
func (c *Client) SendImage(ctx context.Context, to, link, caption string) (*SendReceipt, error) {
	return c.sendMedia(ctx, to, "image", link, caption, "")
}

// SendDocument sends a document by public HTTPS URL, with an optional caption and file name.
func (c *Client) SendDocument(ctx context.Context, to, link, caption, filename string) (*SendReceipt, error) {
	return c.sendMedia(ctx, to, "document", link, caption, filename)
}

// SendAudio sends an audio file by public HTTPS URL (WhatsApp audio has no caption).
func (c *Client) SendAudio(ctx context.Context, to, link string) (*SendReceipt, error) {
	return c.sendMedia(ctx, to, "audio", link, "", "")
}

// SendVideo sends a video by public HTTPS URL, with an optional caption.
func (c *Client) SendVideo(ctx context.Context, to, link, caption string) (*SendReceipt, error) {
	return c.sendMedia(ctx, to, "video", link, caption, "")
}

func (c *Client) sendMedia(ctx context.Context, to, kind, link, caption, filename string) (*SendReceipt, error) {
	if strings.TrimSpace(to) == "" {
		return nil, ErrMissingRecipient
	}
	if strings.TrimSpace(link) == "" {
		return nil, ErrInvalidMedia
	}

	media := map[string]any{"link": link}
	if caption != "" {
		media["caption"] = caption
	}
	if filename != "" {
		media["filename"] = filename
	}

	return c.postMessage(ctx, map[string]any{
		"messaging_product": "whatsapp",
		"recipient_type":    "individual",
		"to":                strings.TrimSpace(to),
		"type":              kind,
		kind:                media,
	}, kind)
}

func (c *Client) postMessage(ctx context.Context, payload map[string]any, kind string) (*SendReceipt, error) {
	c.debug(ctx, "sending message", "type", kind)

	raw, err := c.Request(ctx, http.MethodPost, c.messagesEndpoint(), payload)
	if err != nil {
		return nil, err
	}

	receipt := &SendReceipt{Raw: raw}
	var answer struct {
		Messages []struct {
			ID string `json:"id"`
		} `json:"messages"`
	}
	if json.Unmarshal(raw, &answer) == nil && len(answer.Messages) > 0 {
		receipt.MessageID = answer.Messages[0].ID
	}

	return receipt, nil
}

func kindOf(msg Message) string {
	if msg.IsTemplate() {
		return "template"
	}

	return "text"
}

func (c *Client) messagesEndpoint() string {
	return c.baseURL + "/" + c.cfg.PhoneNumberID + "/messages"
}

func (c *Client) debug(ctx context.Context, msg string, args ...any) {
	if c.logger != nil {
		c.logger.DebugContext(ctx, "[whatsapp] "+msg, args...)
	}
}

func (c *Client) retryPolicy() (int, time.Duration) {
	times, sleep := c.cfg.RetryTimes, c.cfg.RetrySleep
	switch {
	case times == 0:
		times = DefaultRetryTimes
	case times < 0:
		times = 0
	}
	if sleep == 0 {
		sleep = DefaultRetrySleep
	}

	return times, sleep
}

// Request makes a raw request to any Graph API URL and returns the JSON
// answer. method is GET (the payload becomes the query string) or anything
// else for a JSON POST. Rate-limited answers (HTTP 429 or error 130429) are
// retried according to Config.RetryTimes; the wait honors ctx.
func (c *Client) Request(ctx context.Context, method, endpoint string, payload map[string]any) (json.RawMessage, error) {
	retries, sleep := c.retryPolicy()

	for attempt := 0; ; attempt++ {
		raw, err := c.do(ctx, method, endpoint, payload)
		if err == nil {
			return raw, nil
		}

		var apiErr *APIError
		retryable := errors.As(err, &apiErr) &&
			(apiErr.Code == CodeHTTPTooManyRequests || apiErr.Code == CodeThroughput || apiErr.HTTPStatus == http.StatusTooManyRequests)
		if !retryable || attempt >= retries {
			return nil, err
		}

		c.debug(ctx, "rate limited, retrying", "attempt", attempt+1)

		timer := time.NewTimer(sleep)
		select {
		case <-ctx.Done():
			timer.Stop()

			return nil, ctx.Err()
		case <-timer.C:
		}
	}
}

func (c *Client) do(ctx context.Context, method, endpoint string, payload map[string]any) (json.RawMessage, error) {
	var req *http.Request
	var err error

	if strings.EqualFold(method, http.MethodGet) {
		target := endpoint
		if len(payload) > 0 {
			u, perr := url.Parse(endpoint)
			if perr != nil {
				return nil, fmt.Errorf("%w: invalid endpoint URL", ErrInvalidConfig)
			}
			query := u.Query()
			for key, value := range payload {
				if s, ok := value.(string); ok {
					query.Set(key, s)
				} else {
					encoded, _ := json.Marshal(value)
					query.Set(key, string(encoded))
				}
			}
			u.RawQuery = query.Encode()
			target = u.String()
		}
		req, err = http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	} else {
		body, merr := json.Marshal(payload)
		if merr != nil {
			return nil, fmt.Errorf("whatsapp: encoding request: %w", merr)
		}
		req, err = http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
		if err == nil {
			req.Header.Set("Content-Type", "application/json")
		}
	}
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidConfig, err)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.cfg.AccessToken)

	resp, err := c.http.Do(req)
	if err != nil {
		// The *url.Error repeats the URL; keep only the cause, token redacted.
		var urlErr *url.Error
		if errors.As(err, &urlErr) {
			err = urlErr.Err
		}
		if ctxErr := ctx.Err(); ctxErr != nil {
			return nil, fmt.Errorf("whatsapp: request failed: %w", ctxErr)
		}

		return nil, fmt.Errorf("whatsapp: request failed: %s", redact(err.Error(), c.cfg.AccessToken))
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return nil, fmt.Errorf("whatsapp: reading response: %w", err)
	}

	var body struct {
		Error *struct {
			Message   string `json:"message"`
			Type      string `json:"type"`
			Code      int    `json:"code"`
			SubCode   int    `json:"error_subcode"`
			FBTraceID string `json:"fbtrace_id"`
		} `json:"error"`
	}
	_ = json.Unmarshal(data, &body)

	if resp.StatusCode >= 200 && resp.StatusCode < 300 && body.Error == nil {
		if !json.Valid(data) {
			data = []byte("null")
		}

		return json.RawMessage(data), nil
	}

	apiErr := &APIError{Code: resp.StatusCode, HTTPStatus: resp.StatusCode}
	if body.Error != nil {
		if body.Error.Code != 0 {
			apiErr.Code = body.Error.Code
		}
		apiErr.Description = redact(body.Error.Message, c.cfg.AccessToken)
		apiErr.Type = body.Error.Type
		apiErr.SubCode = body.Error.SubCode
		apiErr.FBTraceID = body.Error.FBTraceID
	}

	if apiErr.Description == "" {
		apiErr.Description = "Unknown WhatsApp API error"
	}

	return nil, apiErr
}
