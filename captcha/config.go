package captcha

import (
	"fmt"
	"net/url"
	"slices"
	"time"
)

// Default settings applied by New when a Config field is left at its zero value.
const (
	// DefaultScoreThreshold is the minimum reCAPTCHA v3 score.
	DefaultScoreThreshold = 0.5
	// DefaultTimeout is the total request timeout of the default HTTP client.
	DefaultTimeout = 10 * time.Second
	// DefaultConnectTimeout is the connect timeout of the default HTTP client.
	DefaultConnectTimeout = 5 * time.Second
)

// Config holds the client settings. The zero value is not usable: a Secret is
// required.
type Config struct {
	// Driver is the provider. Empty means DriverRecaptcha.
	Driver Driver
	// SiteKey is the public site key used by the widget. Verification itself
	// does not need it, except that hCaptcha receives it as "sitekey".
	SiteKey string
	// Secret is the secret key used to verify tokens. Required. It is never
	// logged, never part of an error and redacted from fmt output.
	Secret string
	// ScoreThreshold is the minimum reCAPTCHA v3 score from 0 to 1. Zero means
	// DefaultScoreThreshold.
	ScoreThreshold float64
	// ExpectedAction is the action every token must carry (reCAPTCHA v3 and
	// Turnstile), when set. Check.Action overrides it per call.
	ExpectedAction string
	// Hostname is a hostname every token must have been solved on, when set.
	// Check.Hostname and Check.Hostnames override it per call.
	Hostname string
	// Hostnames are more hostnames a token may have been solved on. Together
	// with Hostname this is the allow list: the answer's hostname must match
	// one of them, ignoring case and a trailing dot. Blank entries are
	// ignored. With no entries at all the hostname is not checked.
	Hostnames []string
	// OmitRemoteIP stops the client from sending the visitor's IP (remoteip) to
	// the provider. By default the IP in Check.RemoteIP is sent.
	OmitRemoteIP bool
	// VerifyURL overrides the siteverify endpoint, for a proxy, Turnstile's
	// China endpoint or tests. Empty means the driver's official endpoint.
	VerifyURL string
	// Timeout is the total request timeout of the default HTTP client. Zero
	// means DefaultTimeout.
	Timeout time.Duration
	// ConnectTimeout is the connect timeout of the default HTTP client. Zero
	// means DefaultConnectTimeout.
	ConnectTimeout time.Duration
	// Language is the widget language code, for example "tr".
	Language string
	// Theme is the widget theme, such as "light" or "dark".
	Theme string
	// Size is the widget size, such as "normal", "compact" or "invisible".
	Size string
}

// Validate checks the config. The returned error wraps ErrInvalidConfig.
func (c Config) Validate() error {
	if _, err := ParseDriver(string(c.Driver)); err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidConfig, err)
	}
	if c.Secret == "" {
		return fmt.Errorf("%w: %w", ErrInvalidConfig, ErrMissingSecret)
	}
	if c.ScoreThreshold < 0 || c.ScoreThreshold > 1 {
		return fmt.Errorf("%w: the score threshold must be between 0 and 1", ErrInvalidConfig)
	}
	if c.Timeout < 0 || c.ConnectTimeout < 0 {
		return fmt.Errorf("%w: timeouts must not be negative", ErrInvalidConfig)
	}
	if c.VerifyURL != "" {
		if u, err := url.Parse(c.VerifyURL); err != nil || u.Scheme == "" || u.Host == "" {
			return fmt.Errorf("%w: invalid verify URL", ErrInvalidConfig)
		}
	}

	return nil
}

// withDefaults returns c with the zero-value fields filled in.
func (c Config) withDefaults() Config {
	if c.Driver == "" {
		c.Driver = DriverRecaptcha
	}
	c.Hostnames = slices.Clone(c.Hostnames)
	if c.ScoreThreshold == 0 {
		c.ScoreThreshold = DefaultScoreThreshold
	}
	if c.Timeout == 0 {
		c.Timeout = DefaultTimeout
	}
	if c.ConnectTimeout == 0 {
		c.ConnectTimeout = DefaultConnectTimeout
	}

	return c
}

// String redacts the secret.
func (c Config) String() string {
	secret := "<unset>"
	if c.Secret != "" {
		secret = "<redacted>"
	}

	return fmt.Sprintf("captcha.Config{Driver:%q SiteKey:%q Secret:%s ScoreThreshold:%v}", c.Driver, c.SiteKey, secret, c.ScoreThreshold)
}

// GoString makes %#v redact the secret too.
func (c Config) GoString() string { return c.String() }
