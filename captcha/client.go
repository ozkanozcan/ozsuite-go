// Package captcha verifies captcha tokens on the server for Google reCAPTCHA
// v2 and v3, Cloudflare Turnstile and hCaptcha behind one interface, and
// renders the matching widget markup.
//
// It depends only on the standard library. It is the Go counterpart of the PHP
// package anhskohbo/no-captcha. Typical use:
//
//	client, err := captcha.New(captcha.Config{
//		Driver:  captcha.DriverRecaptchaV3,
//		SiteKey: os.Getenv("CAPTCHA_SITE_KEY"),
//		Secret:  os.Getenv("CAPTCHA_SECRET"),
//	})
//	v, err := client.Check(ctx, captcha.Check{Token: token, RemoteIP: ip, Action: "login"})
//	if captcha.IsVerificationFailure(err) {
//		// reject the visitor
//	}
//
// A provider rejection is returned as *APIError, a low score as *ScoreError,
// an action or hostname mismatch as *MismatchError, and local problems wrap
// exported sentinel errors. All of them report Permanent() for retry decisions.
package captcha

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
	"slices"
	"strings"
	"time"
)

const (
	maxResponseBytes = 1 << 20
	userAgent        = "ozsuite-go-captcha/0.1"
)

// Client verifies captcha tokens against the configured provider. It is safe
// for concurrent use.
type Client struct {
	cfg       Config
	verifyURL string
	http      *http.Client
	logger    *slog.Logger
}

// Option customizes a Client.
type Option func(*Client)

// WithHTTPClient sets the HTTP client. Config.Timeout and ConnectTimeout then
// have no effect; the client's own timeout and the context apply.
func WithHTTPClient(c *http.Client) Option {
	return func(client *Client) { client.http = c }
}

// WithVerifyURL overrides the siteverify endpoint, like Config.VerifyURL. It
// takes precedence over Config.VerifyURL.
func WithVerifyURL(verifyURL string) Option {
	return func(client *Client) { client.verifyURL = verifyURL }
}

// WithLogger makes the client log one debug line for each failed verification.
// The token and the secret are never logged.
func WithLogger(l *slog.Logger) Option {
	return func(client *Client) { client.logger = l }
}

// New builds a client. A bad config or option returns an error wrapping
// ErrInvalidConfig; a missing secret also wraps ErrMissingSecret.
func New(cfg Config, opts ...Option) (*Client, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	cfg = cfg.withDefaults()

	c := &Client{cfg: cfg, verifyURL: cfg.VerifyURL}
	for _, opt := range opts {
		opt(c)
	}

	if c.verifyURL == "" {
		c.verifyURL = cfg.Driver.VerifyURL()
	}
	if u, err := url.Parse(c.verifyURL); err != nil || u.Scheme == "" || u.Host == "" {
		return nil, fmt.Errorf("%w: invalid verify URL %q", ErrInvalidConfig, c.verifyURL)
	}

	if c.http == nil {
		c.http = newHTTPClient(cfg)
	}

	return c, nil
}

func newHTTPClient(cfg Config) *http.Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.DialContext = (&net.Dialer{Timeout: cfg.ConnectTimeout, KeepAlive: 30 * time.Second}).DialContext

	return &http.Client{Timeout: cfg.Timeout, Transport: transport}
}

// Config returns the settings the client was built with, with defaults applied.
func (c *Client) Config() Config { return c.cfg }

// Driver returns the configured driver.
func (c *Client) Driver() Driver { return c.cfg.Driver }

// Verification is what a successful siteverify call returned.
type Verification struct {
	// Score is the score, for reCAPTCHA v3. Zero for the other drivers.
	Score float64
	// Action is the action the token was issued for (reCAPTCHA v3, Turnstile).
	Action string
	// Hostname is the hostname the challenge was solved on.
	Hostname string
	// ChallengeTS is when the challenge was loaded or solved, as the provider formats it.
	ChallengeTS string
}

// Check is one verification, with per-call overrides of the configured
// expectations.
type Check struct {
	// Token is the captcha response from the widget. Required.
	Token string
	// RemoteIP is the visitor's IP address, sent as remoteip unless
	// Config.OmitRemoteIP is set. Empty sends nothing.
	RemoteIP string
	// Action is the action the token must carry, instead of Config.ExpectedAction.
	Action string
	// MinScore is the minimum reCAPTCHA v3 score, instead of Config.ScoreThreshold.
	// Zero means the configured threshold.
	MinScore float64
	// Hostname is the hostname the token must have been solved on, instead of
	// Config.Hostname and Config.Hostnames.
	Hostname string
	// Hostnames are the hostnames the token may have been solved on, instead of
	// Config.Hostname and Config.Hostnames. Together with Hostname they form
	// the allow list of this call.
	Hostnames []string
}

type siteVerifyResponse struct {
	Success     bool     `json:"success"`
	Score       *float64 `json:"score"`
	Action      string   `json:"action"`
	Hostname    string   `json:"hostname"`
	ChallengeTS string   `json:"challenge_ts"`
	ErrorCodes  []string `json:"error-codes"`
}

// Verify verifies a token with the configured expectations. remoteIP may be
// empty. See Check for the errors.
func (c *Client) Verify(ctx context.Context, token, remoteIP string) (*Verification, error) {
	return c.Check(ctx, Check{Token: token, RemoteIP: remoteIP})
}

// Check verifies a token with per-call overrides.
//
// It returns ErrMissingToken for an empty token, ErrTimeout, ErrInvalidResponse
// or a wrapped transport error when the provider cannot be reached or answers
// nonsense, and the verification failures *APIError, *ScoreError, *MismatchError
// and ErrMissingScore. Use IsVerificationFailure to tell a failed visitor from
// a broken setup. A cancelled ctx returns an error wrapping ctx.Err().
func (c *Client) Check(ctx context.Context, check Check) (*Verification, error) {
	token := strings.TrimSpace(check.Token)
	if token == "" {
		return nil, ErrMissingToken
	}

	response, status, err := c.siteverify(ctx, token, check.RemoteIP)
	if err != nil {
		c.logFailure(ctx, err)

		return nil, err
	}

	verification, err := c.evaluate(response, status, check)
	if err != nil {
		c.logFailure(ctx, err)

		return nil, err
	}

	return verification, nil
}

func (c *Client) logFailure(ctx context.Context, err error) {
	if c.logger != nil {
		c.logger.DebugContext(ctx, "captcha verification failed", "driver", string(c.cfg.Driver), "error", err.Error())
	}
}

func (c *Client) siteverify(ctx context.Context, token, remoteIP string) (*siteVerifyResponse, int, error) {
	form := url.Values{"secret": {c.cfg.Secret}, "response": {token}}
	if remoteIP = strings.TrimSpace(remoteIP); remoteIP != "" && !c.cfg.OmitRemoteIP {
		form.Set("remoteip", remoteIP)
	}
	if c.cfg.Driver == DriverHCaptcha && c.cfg.SiteKey != "" {
		form.Set("sitekey", c.cfg.SiteKey)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.verifyURL, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, 0, fmt.Errorf("%w: %v", ErrInvalidConfig, err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", userAgent)

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, 0, transportError(err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return nil, resp.StatusCode, transportError(err)
	}

	var parsed siteVerifyResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, resp.StatusCode, fmt.Errorf("%w: HTTP %d without a siteverify JSON body", ErrInvalidResponse, resp.StatusCode)
	}
	// The providers answer a verification with exactly 200. Any other status
	// that claims success (201, 204 behind a proxy, a redirect page) is not a
	// verification result, so it fails closed.
	if resp.StatusCode != http.StatusOK && parsed.Success {
		return nil, resp.StatusCode, fmt.Errorf("%w: HTTP %d with success true, expected HTTP 200", ErrInvalidResponse, resp.StatusCode)
	}

	return &parsed, resp.StatusCode, nil
}

// transportError strips the URL from a net/http error and marks timeouts.
func transportError(err error) error {
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		err = urlErr.Err
	}

	var netErr net.Error
	if errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &netErr) && netErr.Timeout()) {
		return fmt.Errorf("%w: %w", ErrTimeout, err)
	}

	return fmt.Errorf("captcha: request failed: %w", err)
}

func (c *Client) evaluate(r *siteVerifyResponse, status int, check Check) (*Verification, error) {
	if !r.Success {
		codes := make([]ErrorCode, len(r.ErrorCodes))
		for i, code := range r.ErrorCodes {
			codes[i] = ErrorCode(code)
		}

		return nil, &APIError{Codes: codes, HTTPStatus: status}
	}

	if allowed := c.allowedHostnames(check); len(allowed) > 0 {
		if !slices.ContainsFunc(allowed, func(expected string) bool { return sameHostname(r.Hostname, expected) }) {
			return nil, &MismatchError{Field: "hostname", Expected: strings.Join(allowed, ", "), Actual: r.Hostname}
		}
	}

	// Only reCAPTCHA v3 and Turnstile echo an action back.
	if c.cfg.Driver.echoesAction() {
		if expected := firstNonEmpty(check.Action, c.cfg.ExpectedAction); expected != "" && r.Action != expected {
			return nil, &MismatchError{Field: "action", Expected: expected, Actual: r.Action}
		}
	}

	v := &Verification{Action: r.Action, Hostname: r.Hostname, ChallengeTS: r.ChallengeTS}
	if r.Score != nil {
		v.Score = *r.Score
	}

	if c.cfg.Driver.ScoreBased() {
		threshold := c.cfg.ScoreThreshold
		if check.MinScore != 0 {
			threshold = check.MinScore
		}
		if r.Score == nil {
			return nil, ErrMissingScore
		}
		if *r.Score < threshold {
			return nil, &ScoreError{Score: *r.Score, Threshold: threshold}
		}
	}

	return v, nil
}

// allowedHostnames returns the hostnames a token may carry: the call's own
// Hostname and Hostnames when it names any, else the configured ones. Blank
// entries are dropped. An empty result means the hostname is not checked.
func (c *Client) allowedHostnames(check Check) []string {
	if allowed := cleanHostnames(check.Hostname, check.Hostnames); len(allowed) > 0 {
		return allowed
	}

	return cleanHostnames(c.cfg.Hostname, c.cfg.Hostnames)
}

func cleanHostnames(single string, list []string) []string {
	var out []string
	for _, name := range append([]string{single}, list...) {
		if name = strings.TrimSpace(name); name != "" {
			out = append(out, name)
		}
	}

	return out
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}

	return ""
}

// sameHostname compares hostnames ignoring case and a trailing dot.
func sameHostname(actual, expected string) bool {
	return actual != "" && strings.EqualFold(strings.TrimSuffix(actual, "."), strings.TrimSuffix(expected, "."))
}
