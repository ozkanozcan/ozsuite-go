package mollie

import (
	"bytes"
	"context"
	"crypto/rand"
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

// IdempotencyHeader carries the idempotency key.
const IdempotencyHeader = "Idempotency-Key"

// Version is sent in the User-Agent (MollieLaravel/x.y.z in the PHP package).
const Version = "0.1.0"

// Doer sends an HTTP request. *http.Client implements it; molliletest provides a mock.
type Doer interface {
	Do(*http.Request) (*http.Response, error)
}

// Option customizes New.
type Option func(*shared)

// WithHTTPClient replaces the default HTTP client (instrumentation, proxies, tests). Timeout and
// ConnectTimeout of the Config only apply to the default one.
func WithHTTPClient(d Doer) Option { return func(s *shared) { s.doer = d } }

// WithLogger logs retries at debug level. Tokens and bodies are never logged.
func WithLogger(l *slog.Logger) Option { return func(s *shared) { s.logger = l } }

type shared struct {
	config Config
	doer   Doer
	retry  RetryPolicy
	logger *slog.Logger
	// skipKeyCheck allows an empty key, for clients that always use WithToken.
	skipKeyCheck bool
}

// Client is a Mollie API client, the counterpart of Mollie\Api\MollieApiClient. It is safe for
// concurrent use. The With* methods return a new handle sharing the connection pool and leave the
// original unchanged, so concurrent goroutines never see each other's token or test mode.
type Client struct {
	sh       *shared
	token    string
	testmode *bool
	headers  http.Header
}

// New builds a client. It returns an error wrapping ErrConfig when no key is set.
func New(cfg Config, opts ...Option) (*Client, error) {
	s := &shared{config: cfg, retry: DefaultRetryPolicy()}
	if cfg.Retry != nil {
		s.retry = *cfg.Retry
	}
	for _, opt := range opts {
		opt(s)
	}
	if strings.TrimSpace(cfg.Key) == "" && !s.skipKeyCheck {
		return nil, configErrorf("no API key or access token is set (MOLLIE_KEY)")
	}
	if s.config.APIURL == "" {
		s.config.APIURL = APIURL
	}
	s.config.APIURL = strings.TrimRight(s.config.APIURL, "/")
	if _, err := url.ParseRequestURI(s.config.APIURL); err != nil {
		return nil, configErrorf("invalid API URL %q", s.config.APIURL)
	}
	if s.doer == nil {
		timeout, connect := cfg.Timeout, cfg.ConnectTimeout
		if timeout <= 0 {
			timeout = 30 * time.Second
		}
		if connect <= 0 {
			connect = 10 * time.Second
		}
		s.doer = &http.Client{
			Timeout:   timeout,
			Transport: &http.Transport{DialContext: (&net.Dialer{Timeout: connect}).DialContext, TLSHandshakeTimeout: connect, Proxy: http.ProxyFromEnvironment},
			// Never follow redirects: a request carrying the key must not be sent to another host.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		}
	}

	return &Client{sh: s, token: strings.TrimSpace(cfg.Key), testmode: cfg.Testmode}, nil
}

// Config returns the configuration the client was built with.
func (c *Client) Config() Config { return c.sh.config }

// RetryPolicy returns the retry policy in use.
func (c *Client) RetryPolicy() RetryPolicy { return c.sh.retry }

// UsesAccessToken reports whether this handle's token is an OAuth access token.
func (c *Client) UsesAccessToken() bool { return IsAccessToken(c.token) }

func (c *Client) clone() *Client {
	dup := *c
	dup.headers = c.headers.Clone()

	return &dup
}

// WithToken returns a handle using another API key or access token (setToken / setAccessToken), for
// example the merchant's token after Mollie Connect.
func (c *Client) WithToken(token string) *Client {
	h := c.clone()
	h.token = strings.TrimSpace(token)

	return h
}

// WithTestmode returns a handle that sends testmode with every request.
func (c *Client) WithTestmode(testmode bool) *Client {
	h := c.clone()
	h.testmode = &testmode

	return h
}

// WithHeader returns a handle that sends an extra header with every request.
func (c *Client) WithHeader(name, value string) *Client {
	h := c.clone()
	if h.headers == nil {
		h.headers = http.Header{}
	}
	h.headers.Set(name, value)

	return h
}

// WithIdempotencyKey returns a handle sending a fixed Idempotency-Key (empty generates a UUID v4).
// Every POST through it sends the same key, so use it for one logical call.
func (c *Client) WithIdempotencyKey(key string) *Client {
	if key == "" {
		key = GenerateIdempotencyKey()
	}

	return c.WithHeader(IdempotencyHeader, key)
}

// GenerateIdempotencyKey returns a random UUID v4.
func GenerateIdempotencyKey() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80

	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}

// request is a call before authentication and retries.
type request struct {
	method string
	path   string
	query  Query
	body   any
	form   url.Values
	// basic is a ready "Basic ..." Authorization value (OAuth client credentials).
	basic string
}

func (c *Client) buildURL(r request) string {
	u := r.path
	if !strings.HasPrefix(u, "http://") && !strings.HasPrefix(u, "https://") {
		u = c.sh.config.APIURL + "/" + strings.TrimLeft(u, "/")
	}
	if enc := r.query.Encode(); enc != "" {
		if strings.Contains(u, "?") {
			u += "&" + enc
		} else {
			u += "?" + enc
		}
	}

	return u
}

func (c *Client) newHTTPRequest(ctx context.Context, r request, key string) (*http.Request, error) {
	var payload []byte
	contentType := ""
	switch {
	case r.form != nil:
		payload, contentType = []byte(r.form.Encode()), "application/x-www-form-urlencoded"
	case r.body != nil || (c.testmode != nil && r.basic == "" && r.method != http.MethodGet && r.method != http.MethodDelete):
		body := r.body
		if body == nil {
			body = map[string]any{}
		}
		raw, err := json.Marshal(body)
		if err != nil {
			return nil, invalidf("%v", err)
		}
		// testmode goes in the body for POST and PATCH, unless the caller set it.
		if c.testmode != nil && r.basic == "" && r.method != http.MethodGet && r.method != http.MethodDelete {
			var obj map[string]any
			if json.Unmarshal(raw, &obj) == nil && obj != nil {
				if _, set := obj["testmode"]; !set {
					obj["testmode"] = *c.testmode
					raw, _ = json.Marshal(obj)
				}
			}
		}
		payload, contentType = raw, "application/json"
	}
	if c.testmode != nil && r.basic == "" && (r.method == http.MethodGet || r.method == http.MethodDelete) && !r.query.Has("testmode") {
		r.query = r.query.With("testmode", fmt.Sprint(*c.testmode))
	}

	req, err := http.NewRequestWithContext(ctx, r.method, c.buildURL(r), bytes.NewReader(payload))
	if err != nil {
		return nil, invalidf("%v", err)
	}
	req.Header.Set("Accept", "application/json")
	agent := "MollieLaravelGo/" + Version
	for _, token := range c.sh.config.VersionStrings {
		agent += " " + token
	}
	req.Header.Set("User-Agent", agent)
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	switch {
	case r.basic != "":
		req.Header.Set("Authorization", r.basic)
	case c.token == "":
		return nil, configErrorf("no API key or access token is set")
	default:
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	if key != "" {
		req.Header.Set(IdempotencyHeader, key)
	}
	for name, values := range c.headers {
		req.Header[name] = append([]string(nil), values...)
	}

	return req, nil
}

func isConnectError(err error) bool {
	var op *net.OpError
	if errors.As(err, &op) && op.Op == "dial" {
		return true
	}
	var dns *net.DNSError

	return errors.As(err, &dns)
}

// do sends a request with authentication, idempotency and retries, and returns the response body.
func (c *Client) do(ctx context.Context, r request) ([]byte, error) {
	// One key per logical call, reused by every retry, so Mollie replays instead of creating twice.
	key := ""
	hasKey := c.headers.Get(IdempotencyHeader) != ""
	if r.method == http.MethodPost && !c.sh.config.DisableIdempotency && !hasKey {
		key = GenerateIdempotencyKey()
	}
	safe := IsSafeToRetry(r.method, hasKey || key != "")
	policy := c.sh.retry

	for retries := 0; ; retries++ {
		req, err := c.newHTTPRequest(ctx, r, key)
		if err != nil {
			return nil, err
		}
		resp, err := c.sh.doer.Do(req)
		if err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			if wait, ok := policy.AfterError(retries, safe, isConnectError(err)); ok {
				c.debug("retrying after a transport error", "retries", retries)
				if err := sleep(ctx, wait); err != nil {
					return nil, err
				}

				continue
			}

			return nil, fmt.Errorf("mollie: request failed: %w", scrub(err))
		}
		body, readErr := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if readErr != nil {
			return nil, fmt.Errorf("mollie: reading the response failed: %w", scrub(readErr))
		}
		if resp.StatusCode < 400 {
			return body, nil
		}
		retryAfter := resp.Header.Get("Retry-After")
		if wait, ok := policy.AfterStatus(retries, safe, resp.StatusCode, retryAfter); ok {
			c.debug("retrying", "retries", retries, "status", resp.StatusCode)
			if err := sleep(ctx, wait); err != nil {
				return nil, err
			}

			continue
		}

		return nil, newAPIError(resp.StatusCode, body, retryAfter)
	}
}

// scrub removes the URL from a *url.Error so the message cannot leak query parameters.
func scrub(err error) error {
	var ue *url.Error
	if errors.As(err, &ue) {
		return ue.Err
	}

	return err
}

func (c *Client) debug(msg string, args ...any) {
	if c.sh.logger != nil {
		c.sh.logger.Debug("[LaravelMollie] "+msg, args...)
	}
}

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

// rawSetter is implemented by Base, so decoded resources keep their complete JSON.
type rawSetter interface{ setRaw(json.RawMessage) }

func decode(body []byte, dst any) error {
	if len(bytes.TrimSpace(body)) == 0 {
		body = []byte("{}")
	}
	if err := json.Unmarshal(body, dst); err != nil {
		return fmt.Errorf("%w: %v", ErrDecode, err)
	}
	if s, ok := dst.(rawSetter); ok {
		s.setRaw(append(json.RawMessage(nil), body...))
	}

	return nil
}

func call[T any](ctx context.Context, c *Client, r request) (*T, error) {
	body, err := c.do(ctx, r)
	if err != nil {
		return nil, err
	}
	out := new(T)
	if err := decode(body, out); err != nil {
		return nil, err
	}

	return out, nil
}

func fetch[T any](ctx context.Context, c *Client, path string, q Query) (*T, error) {
	return call[T](ctx, c, request{method: http.MethodGet, path: path, query: q})
}

func list[T any](ctx context.Context, c *Client, path string, q Query) (*Page[T], error) {
	return fetch[Page[T]](ctx, c, path, q)
}

func create[T any](ctx context.Context, c *Client, path string, body any) (*T, error) {
	return call[T](ctx, c, request{method: http.MethodPost, path: path, body: body})
}

func patch[T any](ctx context.Context, c *Client, path string, body any) (*T, error) {
	return call[T](ctx, c, request{method: http.MethodPatch, path: path, body: body})
}

func remove(ctx context.Context, c *Client, path string) error {
	_, err := c.do(ctx, request{method: http.MethodDelete, path: path})

	return err
}

func removeJSON[T any](ctx context.Context, c *Client, path string) (*T, error) {
	return call[T](ctx, c, request{method: http.MethodDelete, path: path})
}

// Request sends any request to the Mollie API and decodes the JSON answer, for endpoints this
// package does not wrap yet. path is relative to the API host, such as "v2/terminals".
func (c *Client) Request(ctx context.Context, method, path string, body any) (map[string]any, error) {
	out, err := call[map[string]any](ctx, c, request{method: method, path: path, body: body})
	if err != nil {
		return nil, err
	}

	return *out, nil
}

// seg percent-encodes a path segment (an id).
func seg(id string) string { return url.PathEscape(id) }
