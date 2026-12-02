package telegram

import (
	"fmt"
	"net/url"
	"strings"
	"time"
)

// DefaultBaseURL is the public Telegram Bot API server, without the token.
const DefaultBaseURL = "https://api.telegram.org"

// Config holds the client settings. The zero value of every field except
// Token means "off": no default parse mode and no retries. DefaultConfig gives
// the settings of the Rust crate and the PHP package.
type Config struct {
	// Token is the bot token from @BotFather. Required. It is never logged,
	// is redacted from fmt output and is removed from errors.
	Token string
	// ChatID is the default recipient: a chat id, a group id (negative) or
	// @channelname. Used by Client.Deliver when neither the message nor the route names one.
	ChatID string
	// ParseMode is applied to messages that set none. Empty means no default.
	ParseMode ParseMode
	// DisablePreview disables link previews unless a message says otherwise.
	DisablePreview bool
	// DisableNotification sends silently unless a message says otherwise.
	DisableNotification bool
	// RetryTimes is how many times an HTTP 429 answer is retried. Zero means no retry.
	RetryTimes int
	// RetrySleep is the wait between retries when Telegram sends no retry_after.
	RetrySleep time.Duration
	// Timeout is the total request timeout of the default HTTP client. Zero means 30s.
	Timeout time.Duration
	// ConnectTimeout is the connect timeout of the default HTTP client. Zero means 10s.
	ConnectTimeout time.Duration
	// Proxy is an optional proxy URL for the default HTTP client.
	Proxy string
}

// DefaultConfig returns a Config with the given token and the defaults of the
// Rust crate: HTML parse mode, 3 retries on 429 with a 1s wait, 30s timeout
// and 10s connect timeout.
func DefaultConfig(token string) Config {
	return Config{
		Token:          token,
		ParseMode:      ParseModeHTML,
		RetryTimes:     3,
		RetrySleep:     time.Second,
		Timeout:        30 * time.Second,
		ConnectTimeout: 10 * time.Second,
	}
}

// Validate checks the config. The returned error wraps ErrInvalidConfig.
func (c Config) Validate() error {
	if strings.TrimSpace(c.Token) == "" {
		return fmt.Errorf("%w: %w", ErrInvalidConfig, ErrMissingToken)
	}
	if c.ParseMode != "" {
		if _, err := ParseModeFrom(string(c.ParseMode)); err != nil {
			return fmt.Errorf("%w: %w", ErrInvalidConfig, err)
		}
	}
	if c.RetryTimes < 0 || c.RetrySleep < 0 {
		return fmt.Errorf("%w: retry settings must not be negative", ErrInvalidConfig)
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

// String redacts the token and the proxy.
func (c Config) String() string {
	token := "<unset>"
	if c.Token != "" {
		token = "<redacted>"
	}
	proxy := "<unset>"
	if c.Proxy != "" {
		proxy = "<redacted>"
	}

	return fmt.Sprintf("telegram.Config{Token:%s ChatID:%q ParseMode:%q DisablePreview:%t DisableNotification:%t RetryTimes:%d RetrySleep:%s Proxy:%s}",
		token, c.ChatID, c.ParseMode, c.DisablePreview, c.DisableNotification, c.RetryTimes, c.RetrySleep, proxy)
}

// GoString makes %#v redact the token too.
func (c Config) GoString() string { return c.String() }
