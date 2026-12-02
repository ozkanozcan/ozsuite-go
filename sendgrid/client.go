// Package sendgrid is a client for SendGrid's v3 Mail Send API.
//
// It builds the request for personalizations, from and reply-to, text and
// HTML content, attachments, categories, custom args, dynamic templates and
// sandbox mode, and maps SendGrid's refusals to typed errors. It depends only
// on the standard library. Typical use:
//
//	client, err := sendgrid.New(sendgrid.Config{APIKey: os.Getenv("SENDGRID_API_KEY")})
//	receipt, err := client.Send(ctx, sendgrid.Mail{
//		From:    sendgrid.Address{Email: "hello@example.com", Name: "Acme"},
//		To:      []sendgrid.Address{{Email: "taylor@example.com"}},
//		Subject: "Hi",
//		Text:    "Hello",
//	})
//
// SendGrid refusals are returned as *APIError; local problems wrap exported
// sentinel errors. Both report Permanent() for retry decisions.
package sendgrid

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	maxResponseBytes = 1 << 20
	maxErrorBody     = 500
)

// Client talks to the SendGrid Mail Send API. It is safe for concurrent use.
type Client struct {
	cfg     Config
	baseURL string
	http    *http.Client
}

// Option customizes a Client.
type Option func(*Client)

// WithHTTPClient sets the HTTP client. Config.Timeout and ConnectTimeout then
// have no effect. The client should not follow redirects to other hosts with
// the Authorization header; Go's net/http already drops it across hosts.
func WithHTTPClient(c *http.Client) Option {
	return func(client *Client) { client.http = c }
}

// WithBaseURL overrides the API base URL (DefaultBaseURL), for EU data
// residency (EUBaseURL), proxies and tests.
func WithBaseURL(baseURL string) Option {
	return func(client *Client) { client.baseURL = baseURL }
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

	c.baseURL = strings.TrimRight(strings.TrimSpace(c.baseURL), "/")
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

	return &http.Client{
		Timeout:   timeout,
		Transport: transport,
		// The Authorization header must only ever reach SendGrid.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

// Config returns the settings the client was built with.
func (c *Client) Config() Config { return c.cfg }

// BaseURL returns the API base URL the client sends to.
func (c *Client) BaseURL() string { return c.baseURL }

// Receipt is what SendGrid reports for an accepted email.
type Receipt struct {
	// MessageID is the X-Message-Id response header, empty when absent.
	MessageID string
	// Status is the HTTP status: 202 normally, 200 in sandbox mode.
	Status int
}

// Send delivers one mail with POST {base}/v3/mail/send. Invalid mail returns
// one of the package's sentinel errors without calling SendGrid, a non-2xx
// answer returns *APIError, and a request that got no answer returns the
// transport error (including context cancellation) wrapped.
func (c *Client) Send(ctx context.Context, mail Mail) (*Receipt, error) {
	payload, err := mail.Payload()
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/v3/mail/send", bytes.NewReader(payload))
	if err != nil {
		return nil, fmt.Errorf("sendgrid: building the request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+c.cfg.APIKey)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	res, err := c.http.Do(req)
	if err != nil {
		// url.Error carries the URL only, never the Authorization header.
		return nil, fmt.Errorf("sendgrid: request failed: %w", err)
	}
	defer res.Body.Close()

	body, err := io.ReadAll(io.LimitReader(res.Body, maxResponseBytes))
	if err != nil {
		return nil, fmt.Errorf("sendgrid: reading the response: %w", err)
	}
	if res.StatusCode < 200 || res.StatusCode > 299 {
		return nil, newAPIError(res.StatusCode, body)
	}

	return &Receipt{MessageID: res.Header.Get("X-Message-Id"), Status: res.StatusCode}, nil
}

func newAPIError(status int, body []byte) *APIError {
	var parsed struct {
		Errors []APIErrorItem `json:"errors"`
	}
	_ = json.Unmarshal(body, &parsed)

	raw := string(body)
	if r := []rune(raw); len(r) > maxErrorBody {
		raw = string(r[:maxErrorBody])
	}

	return &APIError{Status: status, Errors: parsed.Errors, Body: raw}
}
