package netgsm

import (
	"fmt"
	"net/url"
	"strings"
	"time"
)

// DefaultBaseURL is the public NetGSM API base URL.
const DefaultBaseURL = "https://api.netgsm.com.tr"

// Config holds the client settings.
type Config struct {
	// Usercode is the subscriber number (API user). Required.
	Usercode string
	// Password is the API password. Required. It is never logged and is
	// redacted from fmt output.
	Password string
	// Header is the default approved sender name (msgheader). It can be
	// overridden per message with Options.Header.
	Header string
	// Encoding is the default character set. Empty means EncodingTurkish.
	Encoding Encoding
	// AppName is the optional appname sent with requests.
	AppName string
	// IYSFilter is the raw iysfilter value for commercial messages.
	IYSFilter string
	// PartnerCode is the raw partnercode value.
	PartnerCode string
	// Timeout is the total request timeout of the default HTTP client. Zero means 30s.
	Timeout time.Duration
	// ConnectTimeout is the connect timeout of the default HTTP client. Zero means 10s.
	ConnectTimeout time.Duration
	// Proxy is an optional proxy URL for the default HTTP client.
	Proxy string
}

// Validate checks the config. The returned error wraps ErrInvalidConfig.
func (c Config) Validate() error {
	if strings.TrimSpace(c.Usercode) == "" || c.Password == "" {
		return fmt.Errorf("%w: %w", ErrInvalidConfig, ErrMissingCredentials)
	}
	if c.Encoding != "" {
		if _, err := ParseEncoding(string(c.Encoding)); err != nil {
			return fmt.Errorf("%w: %w", ErrInvalidConfig, err)
		}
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

	return fmt.Sprintf("netgsm.Config{Usercode:%q Password:%s Header:%q Encoding:%q}", c.Usercode, password, c.Header, c.Encoding)
}

// GoString makes %#v redact the password too.
func (c Config) GoString() string { return c.String() }
