package sendgrid

import (
	"fmt"
	"time"
)

const (
	// DefaultBaseURL is the global SendGrid API base URL.
	DefaultBaseURL = "https://api.sendgrid.com"
	// EUBaseURL is the EU data residency base URL (it needs an EU regional subuser).
	EUBaseURL = "https://api.eu.sendgrid.com"
)

// Config holds the client settings.
type Config struct {
	// APIKey is the SendGrid API key ("SG...") with the "Mail Send"
	// permission. Required. It is never logged and is redacted from fmt output.
	APIKey string
	// Timeout is the total request timeout of the default HTTP client. Zero means 30s.
	Timeout time.Duration
	// ConnectTimeout is the connect timeout of the default HTTP client. Zero means 10s.
	ConnectTimeout time.Duration
}

// Validate checks the config. The returned error wraps ErrInvalidConfig.
func (c Config) Validate() error {
	if c.APIKey == "" {
		return fmt.Errorf("%w: %w", ErrInvalidConfig, ErrMissingAPIKey)
	}
	if c.Timeout < 0 || c.ConnectTimeout < 0 {
		return fmt.Errorf("%w: timeouts must not be negative", ErrInvalidConfig)
	}

	return nil
}

// String redacts the API key.
func (c Config) String() string {
	key := "<unset>"
	if c.APIKey != "" {
		key = "<redacted>"
	}

	return fmt.Sprintf("sendgrid.Config{APIKey:%s Timeout:%s ConnectTimeout:%s}", key, c.Timeout, c.ConnectTimeout)
}

// GoString makes %#v redact the API key too.
func (c Config) GoString() string { return c.String() }
