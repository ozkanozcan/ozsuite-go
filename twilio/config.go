package twilio

import (
	"fmt"
	"net/url"
	"strings"
	"time"
)

// DefaultBaseURL is the public Twilio REST API base URL.
const DefaultBaseURL = "https://api.twilio.com"

// Config holds the client settings.
//
// Authentication is HTTP Basic, like the PHP package: the Account SID with the
// auth token, or an API key (APIKeySID with APIKeySecret) together with the
// Account SID. The API key wins when both are set.
type Config struct {
	// AccountSID is the Account SID (AC...). Required.
	AccountSID string
	// AuthToken is the account auth token. It is also the key of webhook
	// signatures. Redacted from fmt output.
	AuthToken string
	// APIKeySID is the API key SID (SK...), the PHP package's "username".
	APIKeySID string
	// APIKeySecret is the API key secret, the PHP package's "password".
	// Redacted from fmt output.
	APIKeySecret string
	// From is the default sender number (E.164, or a WhatsApp or short code).
	From string
	// AlphanumericSender is the alphanumeric sender id used by messages that
	// set UseAlphanumericSender.
	AlphanumericSender string
	// MessagingServiceSID is the default Messaging Service SID (MG...).
	MessagingServiceSID string
	// ShortenURLs turns on Twilio's URL shortener for text messages.
	ShortenURLs bool
	// DebugTo, when set, replaces the recipient of every message and call. Use
	// it in development.
	DebugTo string
	// Timeout is the total request timeout of the default HTTP client. Zero means 30s.
	Timeout time.Duration
	// ConnectTimeout is the connect timeout of the default HTTP client. Zero means 10s.
	ConnectTimeout time.Duration
	// Proxy is an optional proxy URL for the default HTTP client.
	Proxy string
}

// credentials returns the Basic auth pair, or false when nothing usable is configured.
func (c Config) credentials() (user, password string, ok bool) {
	if strings.TrimSpace(c.AccountSID) == "" {
		return "", "", false
	}
	if c.APIKeySID != "" && c.APIKeySecret != "" {
		return c.APIKeySID, c.APIKeySecret, true
	}
	if c.AuthToken != "" {
		return c.AccountSID, c.AuthToken, true
	}

	return "", "", false
}

// Validate checks the config. The returned error wraps ErrInvalidConfig.
func (c Config) Validate() error {
	if _, _, ok := c.credentials(); !ok {
		return fmt.Errorf("%w: %w", ErrInvalidConfig, ErrMissingCredentials)
	}
	if c.Timeout < 0 || c.ConnectTimeout < 0 {
		return fmt.Errorf("%w: timeouts must not be negative", ErrInvalidConfig)
	}
	if c.Proxy != "" {
		if u, err := url.Parse(c.Proxy); err != nil || u.Host == "" {
			return fmt.Errorf("%w: invalid proxy URL", ErrInvalidConfig)
		}
	}

	return nil
}

// String redacts the secrets.
func (c Config) String() string {
	secret := func(v string) string {
		if v == "" {
			return "<unset>"
		}

		return "<redacted>"
	}

	return fmt.Sprintf("twilio.Config{AccountSID:%q AuthToken:%s APIKeySID:%q APIKeySecret:%s From:%q MessagingServiceSID:%q}",
		c.AccountSID, secret(c.AuthToken), c.APIKeySID, secret(c.APIKeySecret), c.From, c.MessagingServiceSID)
}

// GoString makes %#v redact the secrets too.
func (c Config) GoString() string { return c.String() }
