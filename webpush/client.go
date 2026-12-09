// Package webpush sends Web Push notifications to browsers (RFC 8030) with
// VAPID authentication (RFC 8292) and aes128gcm payload encryption (RFC 8291,
// RFC 8188).
//
// It depends only on the standard library. It is the Go counterpart of the
// PHP package laravel-notification-channels/webpush and of the library it
// wraps, minishlink/web-push. Typical use:
//
//	keys, err := webpush.LoadVAPIDKeys(publicKey, privateKey)
//	client, err := webpush.New(webpush.Config{Subject: "mailto:admin@example.com", Keys: keys})
//	sub, err := webpush.ParseSubscription(browserJSON)
//	message := webpush.NewMessage().WithTitle("Approved!").WithBody("Your account was approved!")
//	report, err := client.SendMessage(ctx, sub, message)
//	if report.Expired() { /* delete the subscription */ }
//
// Push service refusals are returned as *APIError; local problems wrap
// exported sentinel errors. Both report Permanent() for retry decisions.
package webpush

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// DefaultMaxConcurrency is how many subscriptions SendMany sends to at the
// same time by default.
const DefaultMaxConcurrency = 20

const bodyExcerpt = 512

// Config holds the settings of a client.
type Config struct {
	// Subject is the VAPID contact: an https: URL or a mailto: address (VAPID_SUBJECT).
	Subject string
	// Keys is the VAPID key pair. When nil, PublicKey and PrivateKey, or
	// PEMFile, are loaded.
	Keys *VAPIDKeys
	// PublicKey is the base64url VAPID public key (VAPID_PUBLIC_KEY).
	PublicKey string
	// PrivateKey is the base64url VAPID private key (VAPID_PRIVATE_KEY). It is
	// redacted from fmt output.
	PrivateKey string
	// PEMFile is the path of a PEM private key (VAPID_PEM_FILE). It wins over
	// PublicKey and PrivateKey, as in the PHP library.
	PEMFile string
	// Padding is the automatic padding (WEBPUSH_AUTOMATIC_PADDING). The zero
	// value pads to CompatPaddingLength.
	Padding Padding
	// Expiration is the lifetime of VAPID tokens. Zero means
	// DefaultVAPIDExpiration; it may not exceed MaxVAPIDExpiration.
	Expiration time.Duration
	// Timeout is the request timeout of the default HTTP client. Zero means 30s.
	Timeout time.Duration
	// MaxConcurrency is how many requests SendMany runs at the same time. Zero
	// means DefaultMaxConcurrency.
	MaxConcurrency int
}

// Validate checks the settings that need no file access. Errors wrap ErrInvalidConfig.
func (c Config) Validate() error {
	if err := ValidateSubject(c.Subject); err != nil {
		return fmt.Errorf("%w: %w (got %q)", ErrInvalidConfig, err, c.Subject)
	}
	if c.Keys == nil && c.PEMFile == "" && (c.PublicKey == "" || c.PrivateKey == "") {
		return fmt.Errorf("%w: %w", ErrInvalidConfig, ErrMissingVAPIDKeys)
	}
	if err := c.Padding.validate(); err != nil {
		return err
	}
	if c.Expiration < 0 || c.Expiration > MaxVAPIDExpiration {
		return fmt.Errorf("%w: the VAPID expiration must be between 0 and 24h", ErrInvalidConfig)
	}
	if c.Timeout < 0 || c.MaxConcurrency < 0 {
		return fmt.Errorf("%w: Timeout and MaxConcurrency must not be negative", ErrInvalidConfig)
	}

	return nil
}

// String redacts the private key.
func (c Config) String() string {
	private := "<unset>"
	if c.PrivateKey != "" || c.Keys != nil {
		private = "<redacted>"
	}

	return fmt.Sprintf("webpush.Config{Subject: %q, PublicKey: %q, PrivateKey: %s, PEMFile: %q, Padding: %d, Expiration: %s, Timeout: %s, MaxConcurrency: %d}",
		c.Subject, c.PublicKey, private, c.PEMFile, c.Padding, c.Expiration, c.Timeout, c.MaxConcurrency)
}

// GoString redacts the private key from %#v output.
func (c Config) GoString() string { return c.String() }

// Client sends push messages. It is safe for concurrent use.
type Client struct {
	cfg     Config
	keys    *VAPIDKeys
	http    *http.Client
	logger  *slog.Logger
	now     func() time.Time
	entropy entropy

	mu      sync.Mutex
	headers map[string]cachedHeader
}

type cachedHeader struct {
	value   string
	expires time.Time
}

// Option customizes a Client.
type Option func(*Client)

// WithHTTPClient sets the HTTP client. Config.Timeout then has no effect.
func WithHTTPClient(c *http.Client) Option {
	return func(client *Client) { client.http = c }
}

// WithLogger makes the client log one debug line per request. Endpoints and
// payloads are never logged, only the push service origin and the status.
func WithLogger(l *slog.Logger) Option {
	return func(client *Client) { client.logger = l }
}

// WithClock sets the clock used for VAPID token expiry, for tests.
func WithClock(now func() time.Time) Option {
	return func(client *Client) { client.now = now }
}

// New builds a client and loads the VAPID keys. A bad config or key returns an
// error wrapping ErrInvalidConfig or ErrInvalidVAPIDKeys.
func New(cfg Config, opts ...Option) (*Client, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}

	keys := cfg.Keys
	var err error
	switch {
	case keys != nil:
	case cfg.PEMFile != "":
		keys, err = LoadVAPIDKeysFile(cfg.PEMFile)
	default:
		keys, err = LoadVAPIDKeys(cfg.PublicKey, cfg.PrivateKey)
	}
	if err != nil {
		return nil, err
	}

	c := &Client{cfg: cfg, keys: keys, now: time.Now, entropy: randomEntropy, headers: map[string]cachedHeader{}}
	for _, opt := range opts {
		opt(c)
	}
	if c.http == nil {
		timeout := cfg.Timeout
		if timeout == 0 {
			timeout = 30 * time.Second
		}
		c.http = &http.Client{Timeout: timeout}
	}

	return c, nil
}

// Config returns the settings the client was built with.
func (c *Client) Config() Config { return c.cfg }

// Keys returns the VAPID key pair. Its PublicKey is the applicationServerKey
// for the browser.
func (c *Client) Keys() *VAPIDKeys { return c.keys }

// Report is the outcome of sending to one subscription (MessageSentReport in
// the PHP library).
type Report struct {
	// Endpoint is the subscription's endpoint.
	Endpoint string
	// Status is the HTTP status of the push service, 0 when no answer came.
	Status int
	// Body is the start of the response body (at most 512 bytes).
	Body string
	// Location is the message URL a push service returns with 201 Created.
	Location string
	// Err is why sending failed, nil on success. It is an *APIError for a
	// non-2xx answer.
	Err error
}

// Success reports whether the push service accepted the message.
func (r *Report) Success() bool { return r.Err == nil && r.Status >= 200 && r.Status < 300 }

// Expired reports a 404 or 410 answer: the subscription no longer exists and
// should be deleted (isSubscriptionExpired in PHP).
func (r *Report) Expired() bool { return r.Status == 404 || r.Status == 410 }

// SendMessage sends a [Message] or [DeclarativeMessage] to one subscription.
// It returns the report and, on failure, the same error as report.Err.
func (c *Client) SendMessage(ctx context.Context, sub Subscription, msg Payload) (*Report, error) {
	payload, err := msg.Payload()
	if err != nil {
		report := &Report{Endpoint: sub.Endpoint, Err: err}
		return report, err
	}

	return c.Send(ctx, sub, payload, msg.PushOptions())
}

// Send encrypts payload for the subscription and posts it to its push
// service. The body is always aes128gcm, also for a subscription stored with
// the legacy aesgcm coding. A nil or empty payload sends a message without a body, which needs
// no subscription keys. The report is never nil; on failure its Err is also
// returned.
func (c *Client) Send(ctx context.Context, sub Subscription, payload []byte, opts Options) (*Report, error) {
	report := &Report{Endpoint: sub.Endpoint}
	report.Err = c.send(ctx, sub, payload, opts, report)

	return report, report.Err
}

// SendMany sends the same payload to several subscriptions, one request each,
// and returns a report per subscription in the same order. A failing
// subscription never stops the others. At most Config.MaxConcurrency requests
// run at the same time.
func (c *Client) SendMany(ctx context.Context, subs []Subscription, payload []byte, opts Options) []*Report {
	limit := c.cfg.MaxConcurrency
	if limit <= 0 {
		limit = DefaultMaxConcurrency
	}

	reports := make([]*Report, len(subs))
	slots := make(chan struct{}, limit)
	var wg sync.WaitGroup
	for i, sub := range subs {
		slots <- struct{}{}
		wg.Add(1)
		go func() {
			defer func() { <-slots; wg.Done() }()
			reports[i], _ = c.Send(ctx, sub, payload, opts)
		}()
	}
	wg.Wait()

	return reports
}

func (c *Client) send(ctx context.Context, sub Subscription, payload []byte, opts Options, report *Report) error {
	if err := opts.Validate(); err != nil {
		return err
	}
	if err := sub.Validate(); err != nil {
		return err
	}
	if len(payload) > MaxPayloadLength {
		return ErrPayloadTooLarge
	}
	audience, err := Audience(sub.Endpoint)
	if err != nil {
		return err
	}

	var body []byte
	header := http.Header{}
	if len(payload) > 0 {
		public, auth, err := sub.keys()
		if err != nil {
			return err
		}
		if public == nil {
			return fmt.Errorf("%w: a payload needs the p256dh and auth keys", ErrInvalidSubscription)
		}
		ephemeral, salt, err := c.entropy()
		if err != nil {
			return err
		}
		body, err = encrypt(payload, public, auth, c.cfg.Padding.Length(), ephemeral, salt)
		if err != nil {
			return err
		}
		contentType := opts.ContentType
		if contentType == "" {
			contentType = "application/octet-stream"
		}
		header.Set("Content-Type", contentType)
		header.Set("Content-Encoding", string(AES128GCM))
	}

	authorization, err := c.authorization(audience)
	if err != nil {
		return err
	}
	header.Set("Authorization", authorization)
	header.Set("TTL", strconv.Itoa(opts.ttl()))
	if opts.Urgency != "" {
		header.Set("Urgency", string(opts.Urgency))
	}
	if opts.Topic != "" {
		header.Set("Topic", opts.Topic)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, sub.Endpoint, bytes.NewReader(body))
	if err != nil {
		return scrubURL(err)
	}
	req.Header = header
	req.ContentLength = int64(len(body))

	resp, err := c.http.Do(req)
	if err != nil {
		return scrubURL(err)
	}
	defer func() { _ = resp.Body.Close() }()

	raw, _ := io.ReadAll(io.LimitReader(resp.Body, bodyExcerpt))
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<16))
	report.Status = resp.StatusCode
	report.Body = strings.TrimSpace(string(raw))
	report.Location = resp.Header.Get("Location")

	if c.logger != nil {
		c.logger.DebugContext(ctx, "[webpush] message sent", "push_service", audience, "status", resp.StatusCode)
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		apiErr := &APIError{Status: resp.StatusCode, Origin: audience, Body: report.Body}
		if seconds, err := strconv.Atoi(strings.TrimSpace(resp.Header.Get("Retry-After"))); err == nil && seconds > 0 {
			apiErr.RetryAfter = time.Duration(seconds) * time.Second
		}

		return apiErr
	}

	return nil
}

// authorization returns the VAPID header for an audience. Headers are reused
// until less than half of their lifetime is left (setReuseVAPIDHeaders in PHP).
func (c *Client) authorization(audience string) (string, error) {
	lifetime := c.cfg.Expiration
	if lifetime == 0 {
		lifetime = DefaultVAPIDExpiration
	}
	now := c.now()

	c.mu.Lock()
	defer c.mu.Unlock()

	if cached, ok := c.headers[audience]; ok && cached.expires.Sub(now) > lifetime/2 {
		return cached.value, nil
	}

	expires := now.Add(lifetime)
	value, err := c.keys.AuthorizationHeader(audience, c.cfg.Subject, expires)
	if err != nil {
		return "", err
	}
	c.headers[audience] = cachedHeader{value: value, expires: expires}

	return value, nil
}

// IsPermanent reports whether err says a retry can never succeed: a local
// validation error or a 4xx answer other than 408 and 429.
func IsPermanent(err error) bool {
	var p interface{ Permanent() bool }

	return errors.As(err, &p) && p.Permanent()
}
