// Package twilio is a client for the Twilio REST API: text messages (SMS, MMS,
// WhatsApp, content templates), voice calls and webhook signature validation.
//
// It depends only on the standard library. Typical use:
//
//	client, err := twilio.New(twilio.Config{AccountSID: "AC...", AuthToken: "...", From: "+15550001111"})
//	res, err := client.Send(ctx, twilio.Message{To: "+15558675309", Body: "Hello"})
//
// Twilio refusals are returned as *APIError; local problems wrap exported
// sentinel errors. Both report Permanent() for retry decisions.
package twilio

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	apiVersion       = "2010-04-01"
	whatsAppPrefix   = "whatsapp:"
	maxResponseBytes = 1 << 20
)

// Client talks to the Twilio REST API. It is safe for concurrent use.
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

// WithBaseURL overrides the API base URL (DefaultBaseURL), for proxies and tests.
func WithBaseURL(baseURL string) Option {
	return func(client *Client) { client.baseURL = baseURL }
}

// WithLogger makes the client log one debug line per request. Message bodies
// and secrets are never logged.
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

// Resource is the JSON Twilio returns for a created Message, a created Call or
// an Account. Only the fields the package itself reads are typed; Raw keeps
// the whole answer.
type Resource struct {
	// SID is the resource SID (SM... message, CA... call, AC... account).
	SID string `json:"sid"`
	// Status is the delivery or account status, such as "queued", "ringing" or "active".
	Status string `json:"status"`
	// To is the recipient of a message or call.
	To string `json:"to"`
	// From is the sender of a message or call.
	From string `json:"from"`
	// FriendlyName is the account name, on the Account resource.
	FriendlyName string `json:"friendly_name"`
	// ErrorCode is the Twilio error code of a failed message, nil when none.
	ErrorCode *int `json:"error_code"`
	// ErrorMessage is the Twilio error message of a failed message.
	ErrorMessage string `json:"error_message"`
	// Raw is the full response body.
	Raw json.RawMessage `json:"-"`
}

// Send sends a text message
// (POST /2010-04-01/Accounts/{AccountSID}/Messages.json).
//
// Config.DebugTo replaces the recipient. The sender is the message's From, else
// Config.From; the message's (or the Config's) Messaging Service SID is sent
// as well. Problems with the message or the sender are returned before any
// request is made.
func (c *Client) Send(ctx context.Context, msg Message) (*Resource, error) {
	form, err := c.messageForm(msg)
	if err != nil {
		return nil, err
	}

	c.debug(ctx, "sending message", "to", form.Get("To"))

	return c.do(ctx, http.MethodPost, "/Messages.json", form)
}

// Call places a voice call
// (POST /2010-04-01/Accounts/{AccountSID}/Calls.json). Config.DebugTo replaces
// the recipient.
func (c *Client) Call(ctx context.Context, call CallMessage) (*Resource, error) {
	form, err := c.callForm(call)
	if err != nil {
		return nil, err
	}

	c.debug(ctx, "placing call", "to", form.Get("To"))

	return c.do(ctx, http.MethodPost, "/Calls.json", form)
}

// FetchAccount fetches the account (GET /2010-04-01/Accounts/{AccountSID}.json),
// a cheap way to verify the credentials. Wrong credentials give an *APIError
// matching ErrAuth.
func (c *Client) FetchAccount(ctx context.Context) (*Resource, error) {
	return c.do(ctx, http.MethodGet, ".json", nil)
}

func (c *Client) messageForm(msg Message) (url.Values, error) {
	if err := msg.Validate(); err != nil {
		return nil, err
	}

	to, err := c.recipient(msg.To)
	if err != nil {
		return nil, err
	}

	serviceSID := first(msg.MessagingServiceSID, c.cfg.MessagingServiceSID)
	from := first(msg.From, c.cfg.From)
	if msg.UseAlphanumericSender && c.cfg.AlphanumericSender != "" {
		from = c.cfg.AlphanumericSender
	}
	if from == "" && serviceSID == "" {
		return nil, ErrMissingFrom
	}

	form := url.Values{}
	if msg.WhatsApp {
		to = withWhatsApp(to)
		if from != "" {
			from = withWhatsApp(from)
		}
	}
	form.Set("To", to)
	set(form, "MessagingServiceSid", serviceSID)
	set(form, "From", from)
	set(form, "Body", strings.TrimSpace(msg.Body))
	if c.cfg.ShortenURLs {
		form.Set("ShortenUrls", "true")
	}
	for _, u := range msg.MediaURLs {
		form.Add("MediaUrl", u)
	}
	for _, a := range msg.PersistentAction {
		form.Add("PersistentAction", a)
	}
	if msg.ContentSID != "" {
		form.Set("ContentSid", msg.ContentSID)
		if len(msg.ContentVariables) > 0 {
			// Marshaling a map of strings cannot fail; keys are sorted, so the output is stable.
			vars, _ := json.Marshal(msg.ContentVariables)
			form.Set("ContentVariables", string(vars))
		}
	}

	set(form, "StatusCallback", msg.StatusCallback)
	set(form, "ApplicationSid", msg.ApplicationSID)
	set(form, "ContentRetention", msg.ContentRetention)
	set(form, "AddressRetention", msg.AddressRetention)
	set(form, "ScheduleType", msg.ScheduleType)
	set(form, "SendAt", msg.SendAt)
	set(form, "RiskCheck", msg.RiskCheck)

	for name, flag := range map[string]*bool{
		"ForceDelivery": msg.ForceDelivery, "ProvideFeedback": msg.ProvideFeedback,
		"SmartEncoded": msg.SmartEncoded, "SendAsMms": msg.SendAsMMS,
	} {
		if flag != nil {
			form.Set(name, strconv.FormatBool(*flag))
		}
	}
	if msg.MaxPrice != nil {
		form.Set("MaxPrice", strconv.FormatFloat(*msg.MaxPrice, 'f', -1, 64))
	}
	if msg.ValidityPeriod != nil {
		form.Set("ValidityPeriod", strconv.Itoa(*msg.ValidityPeriod))
	}
	if msg.Attempt != nil {
		form.Set("Attempt", strconv.Itoa(*msg.Attempt))
	}

	return form, nil
}

func (c *Client) callForm(call CallMessage) (url.Values, error) {
	if err := call.Validate(); err != nil {
		return nil, err
	}

	to, err := c.recipient(call.To)
	if err != nil {
		return nil, err
	}
	from := first(call.From, c.cfg.From)
	if from == "" {
		return nil, ErrMissingFrom
	}

	form := url.Values{"To": {to}, "From": {from}}
	set(form, "Url", call.URL)
	set(form, "Twiml", call.TwiML)
	set(form, "ApplicationSid", call.ApplicationSID)
	set(form, "Method", call.Method)
	set(form, "StatusCallback", call.StatusCallback)
	set(form, "StatusCallbackMethod", call.StatusCallbackMethod)
	set(form, "FallbackUrl", call.FallbackURL)
	set(form, "FallbackMethod", call.FallbackMethod)

	return form, nil
}

func (c *Client) recipient(to string) (string, error) {
	to = first(c.cfg.DebugTo, to)
	if to == "" {
		return "", ErrMissingRecipient
	}

	return to, nil
}

func (c *Client) debug(ctx context.Context, msg string, args ...any) {
	if c.logger != nil {
		c.logger.DebugContext(ctx, "[twilio] "+msg, args...)
	}
}

// apiError is the JSON shape of a Twilio error answer.
type apiError struct {
	Code     *int   `json:"code"`
	Message  string `json:"message"`
	MoreInfo string `json:"more_info"`
}

// do sends one request below /2010-04-01/Accounts/{AccountSID}. suffix is
// appended to the account URL ("/Messages.json" or ".json").
func (c *Client) do(ctx context.Context, method, suffix string, form url.Values) (*Resource, error) {
	user, password, _ := c.cfg.credentials() // validated in New

	endpoint := fmt.Sprintf("%s/%s/Accounts/%s%s", c.baseURL, apiVersion, url.PathEscape(c.cfg.AccountSID), suffix)

	var body io.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint, body)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidConfig, err)
	}
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	req.Header.Set("Accept", "application/json")
	req.SetBasicAuth(user, password)

	resp, err := c.http.Do(req)
	if err != nil {
		// The *url.Error repeats the URL; keep only the cause.
		var urlErr *url.Error
		if errors.As(err, &urlErr) {
			err = urlErr.Err
		}

		return nil, fmt.Errorf("twilio: request failed: %w", err)
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return nil, fmt.Errorf("twilio: reading response: %w", err)
	}

	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		res := &Resource{}
		if err := json.Unmarshal(data, res); err != nil {
			return nil, &APIError{Message: "unexpected Twilio response: " + err.Error(), Status: resp.StatusCode}
		}
		res.Raw = json.RawMessage(data)

		return res, nil
	}

	var body2 apiError
	_ = json.Unmarshal(data, &body2) // a non-JSON body leaves the defaults
	apiErr := &APIError{Code: resp.StatusCode, Message: body2.Message, MoreInfo: body2.MoreInfo, Status: resp.StatusCode}
	if body2.Code != nil {
		apiErr.Code = *body2.Code
	}
	if apiErr.Message == "" {
		apiErr.Message = "unknown Twilio API error"
	}

	return nil, apiErr
}

func first(values ...string) string {
	for _, v := range values {
		if v = strings.TrimSpace(v); v != "" {
			return v
		}
	}

	return ""
}

func set(form url.Values, name, value string) {
	if value = strings.TrimSpace(value); value != "" {
		form.Set(name, value)
	}
}

func withWhatsApp(address string) string {
	if strings.HasPrefix(address, whatsAppPrefix) {
		return address
	}

	return whatsAppPrefix + address
}
