package mutlucell

import (
	"fmt"
	"net/url"
	"strings"
	"time"
)

// DefaultBaseURL is the public Mutlucell SMS gateway base URL.
const DefaultBaseURL = "https://smsgw.mutlucell.com"

// Config holds the client settings.
type Config struct {
	// Username is the account username (the ka attribute). Required.
	Username string
	// Password is the account password, or the API key if one was created
	// (the pwd attribute). Required. It is never logged and is redacted from
	// fmt output.
	Password string
	// Originator is the default sender name (org). It can be overridden per
	// message with Options.Originator. At most 11 ASCII characters.
	Originator string
	// Charset is the default character set. Empty means CharsetTurkish.
	Charset Charset
	// AppendUnsubscribeLink appends Mutlucell's opt-out link to every message
	// (addLinkToEnd). Options.AppendUnsubscribeLink overrides it per request.
	AppendUnsubscribeLink bool
	// BrandCode is the IYS brand code for commercial messages (brandCode).
	BrandCode string
	// Timeout is the total request timeout of the default HTTP client. Zero means 30s.
	Timeout time.Duration
	// ConnectTimeout is the connect timeout of the default HTTP client. Zero means 10s.
	ConnectTimeout time.Duration
	// Proxy is an optional proxy URL for the default HTTP client.
	Proxy string
}

// Validate checks the config. The returned error wraps ErrInvalidConfig.
func (c Config) Validate() error {
	if strings.TrimSpace(c.Username) == "" || c.Password == "" {
		return fmt.Errorf("%w: %w", ErrInvalidConfig, ErrMissingCredentials)
	}
	if c.Charset != "" {
		if _, err := ParseCharset(string(c.Charset)); err != nil {
			return fmt.Errorf("%w: %w", ErrInvalidConfig, err)
		}
	}
	if _, err := checkOriginator(c.Originator); err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidConfig, err)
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

// String redacts the password.
func (c Config) String() string {
	password := "<unset>"
	if c.Password != "" {
		password = "<redacted>"
	}

	return fmt.Sprintf("mutlucell.Config{Username:%q Password:%s Originator:%q Charset:%q}", c.Username, password, c.Originator, c.Charset)
}

// GoString makes %#v redact the password too.
func (c Config) GoString() string { return c.String() }
