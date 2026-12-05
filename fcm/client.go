// Package fcm is a client for the Firebase Cloud Messaging HTTP v1 API.
//
// It depends only on the standard library. The client signs a JWT with a
// Google service account key (RS256), exchanges it for an OAuth2 access token,
// keeps the token until shortly before it expires and calls
// POST /v1/projects/{project}/messages:send. Typical use:
//
//	client, err := fcm.New(fcm.Config{CredentialsFile: "service-account.json"})
//	name, err := client.Send(ctx, fcm.NewMessage().WithNotification("Hi", "There").WithToken(token))
//	report, err := client.SendMulticast(ctx, message, tokens)
//
// FCM refusals are returned as *APIError; local problems wrap exported
// sentinel errors. Both report Permanent() for retry decisions.
package fcm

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
	"strconv"
	"strings"
	"sync"
	"time"
)

const maxResponseBytes = 1 << 20

// Client talks to the FCM HTTP v1 API for one Firebase project. It is safe for
// concurrent use.
type Client struct {
	cfg       Config
	projectID string
	baseURL   string
	tokenURL  string
	http      *http.Client
	logger    *slog.Logger
	tokens    *tokenSource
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

// WithTokenURL overrides the OAuth2 token endpoint, which otherwise is the
// token_uri of the service account key. The JWT audience stays the key's
// token_uri. Use it for tests.
func WithTokenURL(tokenURL string) Option {
	return func(client *Client) { client.tokenURL = tokenURL }
}

// WithLogger makes the client log one debug line per request. Device tokens
// and message contents are never logged.
func WithLogger(l *slog.Logger) Option {
	return func(client *Client) { client.logger = l }
}

// New builds a client and reads the service account key. A bad config, option
// or key returns an error wrapping ErrInvalidConfig or ErrInvalidCredentials.
func New(cfg Config, opts ...Option) (*Client, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}

	account, err := loadServiceAccount(cfg)
	if err != nil {
		return nil, err
	}

	c := &Client{cfg: cfg, baseURL: DefaultBaseURL, projectID: cfg.ProjectID}
	for _, opt := range opts {
		opt(c)
	}

	if c.projectID == "" {
		c.projectID = account.ProjectID
	}
	if c.projectID == "" {
		return nil, fmt.Errorf("%w: no Firebase project id: set ProjectID or use a key with project_id", ErrInvalidConfig)
	}

	c.baseURL = strings.TrimRight(c.baseURL, "/")
	if u, err := url.Parse(c.baseURL); err != nil || u.Scheme == "" || u.Host == "" {
		return nil, fmt.Errorf("%w: invalid base URL %q", ErrInvalidConfig, c.baseURL)
	}
	if c.tokenURL != "" {
		if u, err := url.Parse(c.tokenURL); err != nil || u.Scheme == "" || u.Host == "" {
			return nil, fmt.Errorf("%w: invalid token URL %q", ErrInvalidConfig, c.tokenURL)
		}
	}

	if c.http == nil {
		c.http = newHTTPClient(cfg)
	}

	c.tokens, err = newTokenSource(account, c.tokenURL, c.http)
	if err != nil {
		return nil, err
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

// ProjectID returns the Firebase project the client sends through.
func (c *Client) ProjectID() string { return c.projectID }

// Endpoint returns the send URL, <base>/v1/projects/<project>/messages:send.
func (c *Client) Endpoint() string {
	return c.baseURL + "/v1/projects/" + url.PathEscape(c.projectID) + "/messages:send"
}

// AccessToken returns a valid OAuth2 access token for FCM. The token is
// fetched at most once until it nears expiry.
func (c *Client) AccessToken(ctx context.Context) (string, error) { return c.tokens.get(ctx) }

// ForgetAccessToken drops the cached access token, so the next send fetches a new one.
func (c *Client) ForgetAccessToken() { c.tokens.forget() }

// Send sends a message to the target it carries (token, topic or condition)
// and returns the message name FCM assigned, such as projects/my-app/messages/0:123.
func (c *Client) Send(ctx context.Context, msg Message) (string, error) {
	token, err := c.tokens.get(ctx)
	if err != nil {
		return "", err
	}

	return c.deliver(ctx, msg, token, false)
}

// Validate asks FCM to check the message without delivering it (validate_only).
func (c *Client) Validate(ctx context.Context, msg Message) error {
	token, err := c.tokens.get(ctx)
	if err != nil {
		return err
	}
	_, err = c.deliver(ctx, msg, token, true)

	return err
}

// SendTo sends the message to one target and reports the result instead of
// returning the send error. Only a failure to get an access token is an error.
func (c *Client) SendTo(ctx context.Context, msg Message, target Target) (SendReport, error) {
	token, err := c.tokens.get(ctx)
	if err != nil {
		return SendReport{}, err
	}
	name, err := c.deliver(ctx, msg.AimedAt(target), token, false)

	return SendReport{Target: target, Name: name, Err: err}, nil
}

// SendMulticast sends the message to several device tokens, one request per
// token, and reports each result in the order of the tokens (sendMulticast in
// the PHP SDK). Empty tokens are skipped. A failing token never stops the
// others. At most Config.MaxConcurrency requests run at the same time.
//
// Only a failure to get an access token is an error, because then nothing can
// be sent. Everything else is in the report.
func (c *Client) SendMulticast(ctx context.Context, msg Message, tokens []string) (MulticastReport, error) {
	access, err := c.tokens.get(ctx)
	if err != nil {
		return nil, err
	}

	targets := make([]Target, 0, len(tokens))
	for _, token := range tokens {
		if token != "" {
			targets = append(targets, Target{Kind: KindToken, Value: token})
		}
	}

	limit := c.cfg.MaxConcurrency
	if limit <= 0 {
		limit = DefaultMaxConcurrency
	}

	report := make(MulticastReport, len(targets))
	slots := make(chan struct{}, limit)

	var wg sync.WaitGroup
	for i, target := range targets {
		slots <- struct{}{}
		wg.Add(1)

		go func() {
			defer func() { <-slots; wg.Done() }()

			name, err := c.deliver(ctx, msg.AimedAt(target), access, false)
			report[i] = SendReport{Target: target, Name: name, Err: err}
		}()
	}
	wg.Wait()

	return report, nil
}

func (c *Client) deliver(ctx context.Context, msg Message, accessToken string, validateOnly bool) (string, error) {
	target, ok := msg.Target()
	if !ok {
		return "", ErrMissingTarget
	}

	request := map[string]any{"message": msg.Payload()}
	if validateOnly {
		request["validate_only"] = true
	}
	body, err := json.Marshal(request)
	if err != nil {
		return "", err
	}

	if c.logger != nil {
		c.logger.DebugContext(ctx, "[fcm] sending message", "project", c.projectID, "target", string(target.Kind), "validate_only", validateOnly)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.Endpoint(), bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("Content-Type", "application/json; charset=UTF-8")
	req.Header.Set("Accept", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		return "", scrubURL(err)
	}
	defer func() { _ = resp.Body.Close() }()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return "", scrubURL(err)
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", newAPIError(resp.StatusCode, raw, resp.Header.Get("Retry-After"))
	}

	var answer struct {
		Name string `json:"name"`
	}
	_ = json.Unmarshal(raw, &answer)

	return answer.Name, nil
}

// newAPIError parses the body of a failed response. The FCM error code comes
// from the google.firebase.fcm.v1.FcmError detail; without one it is derived
// from the canonical status.
func newAPIError(status int, body []byte, retryAfter string) *APIError {
	e := &APIError{Status: status, Code: CodeUnspecified}

	var parsed struct {
		Error struct {
			Message string `json:"message"`
			Status  string `json:"status"`
			Details []struct {
				Type            string `json:"@type"`
				ErrorCode       string `json:"errorCode"`
				FieldViolations []struct {
					Field string `json:"field"`
				} `json:"fieldViolations"`
			} `json:"details"`
		} `json:"error"`
	}
	_ = json.Unmarshal(body, &parsed)

	e.Message = parsed.Error.Message
	e.GoogleStatus = parsed.Error.Status
	if e.Message == "" {
		e.Message = strings.TrimSpace(string(body))
		if len(e.Message) > 500 {
			e.Message = e.Message[:500]
		}
		if e.Message == "" {
			e.Message = "HTTP " + strconv.Itoa(status)
		}
	}

	named := false
	for _, detail := range parsed.Error.Details {
		switch {
		case strings.HasSuffix(detail.Type, "google.firebase.fcm.v1.FcmError") && detail.ErrorCode != "":
			e.Code, named = ErrorCode(detail.ErrorCode), true
		case strings.HasSuffix(detail.Type, "google.rpc.BadRequest"):
			for _, violation := range detail.FieldViolations {
				e.Fields = append(e.Fields, violation.Field)
			}
		}
	}
	if !named {
		switch parsed.Error.Status {
		case "INVALID_ARGUMENT":
			e.Code = CodeInvalidArgument
		case "RESOURCE_EXHAUSTED":
			e.Code = CodeQuotaExceeded
		case "UNAVAILABLE":
			e.Code = CodeUnavailable
		case "INTERNAL":
			e.Code = CodeInternal
		}
	}

	if seconds, err := strconv.Atoi(strings.TrimSpace(retryAfter)); err == nil && seconds > 0 {
		e.RetryAfter = time.Duration(seconds) * time.Second
	}

	return e
}

// SendReport is the outcome of sending one message to one target (SendReport in the PHP SDK).
type SendReport struct {
	// Target is the token, topic or condition the message went to.
	Target Target
	// Name is the message name FCM returned. Empty on failure.
	Name string
	// Err is why sending failed, nil on success.
	Err error
}

// Success reports whether FCM accepted the message.
func (r SendReport) Success() bool { return r.Err == nil }

// Failure reports whether sending failed.
func (r SendReport) Failure() bool { return r.Err != nil }

// HasInvalidToken reports that the token should be deleted: FCM answered
// UNREGISTERED, or INVALID_ARGUMENT blaming message.token. It is always false
// for topics and conditions.
func (r SendReport) HasInvalidToken() bool {
	var apiErr *APIError

	return r.Target.Kind == KindToken && errors.As(r.Err, &apiErr) && apiErr.IsInvalidToken()
}

// MulticastReport holds the per-token results of SendMulticast, in the order of the tokens.
type MulticastReport []SendReport

// Successes returns the accepted sends.
func (m MulticastReport) Successes() []SendReport { return m.filter(SendReport.Success) }

// Failures returns the failed sends.
func (m MulticastReport) Failures() []SendReport { return m.filter(SendReport.Failure) }

// HasFailures reports whether any send failed.
func (m MulticastReport) HasFailures() bool { return len(m.Failures()) > 0 }

// ValidTokens returns the tokens FCM accepted.
func (m MulticastReport) ValidTokens() []string { return values(m.Successes()) }

// InvalidTokens returns the tokens that should be deleted (see SendReport.HasInvalidToken).
func (m MulticastReport) InvalidTokens() []string {
	return values(m.filter(SendReport.HasInvalidToken))
}

func (m MulticastReport) filter(keep func(SendReport) bool) []SendReport {
	var out []SendReport
	for _, report := range m {
		if keep(report) {
			out = append(out, report)
		}
	}

	return out
}

func values(reports []SendReport) []string {
	var out []string
	for _, report := range reports {
		out = append(out, report.Target.Value)
	}

	return out
}
