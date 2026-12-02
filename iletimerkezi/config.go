package iletimerkezi

import (
	"fmt"
	"net/url"
	"strings"
	"time"
)

// DefaultBaseURL is the public İleti Merkezi API base URL.
const DefaultBaseURL = "https://api.iletimerkezi.com"

// Config holds the client settings.
type Config struct {
	// Key is the API key. Required. It is redacted from fmt output.
	Key string
	// Hash is the API hash. Required. It is redacted from fmt output.
	Hash string
	// Sender is the default approved sender, at most 11 characters and no
	// Turkish characters. It can be overridden per message with Options.Sender.
	Sender string
	// DisableIYS turns the İYS consent check off by default. The zero value
	// checks every message, which the law requires for commercial messages.
	// Options.IYS overrides it per message.
	DisableIYS bool
	// IYSList is the default İYS list. Empty means IYSIndividual.
	IYSList IYSList
	// Timeout is the total request timeout of the default HTTP client. Zero means 30s.
	Timeout time.Duration
	// ConnectTimeout is the connect timeout of the default HTTP client. Zero means 10s.
	ConnectTimeout time.Duration
	// Proxy is an optional proxy URL for the default HTTP client.
	Proxy string
}

// Validate checks the config. The returned error wraps ErrInvalidConfig.
func (c Config) Validate() error {
	if strings.TrimSpace(c.Key) == "" || strings.TrimSpace(c.Hash) == "" {
		return fmt.Errorf("%w: %w", ErrInvalidConfig, ErrMissingCredentials)
	}
	if c.IYSList != "" {
		if _, err := ParseIYSList(string(c.IYSList)); err != nil {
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

// String redacts the key and the hash.
func (c Config) String() string {
	redacted := func(secret string) string {
		if secret == "" {
			return "<unset>"
		}

		return "<redacted>"
	}

	return fmt.Sprintf("iletimerkezi.Config{Key:%s Hash:%s Sender:%q DisableIYS:%t IYSList:%q}",
		redacted(c.Key), redacted(c.Hash), c.Sender, c.DisableIYS, c.IYSList)
}

// GoString makes %#v redact the credentials too.
func (c Config) GoString() string { return c.String() }
