package whatsapp

import (
	"fmt"
	"net/url"
	"strings"
	"time"
)

// DefaultAPIVersion is the Graph API version used by DefaultBaseURL.
const DefaultAPIVersion = "v27.0"

// DefaultBaseURL is the public Graph API base URL, including the version and
// without the phone number id.
const DefaultBaseURL = "https://graph.facebook.com/" + DefaultAPIVersion

// Default retry settings for rate-limited answers.
const (
	// DefaultRetryTimes is how many times a rate-limited request is retried.
	DefaultRetryTimes = 3
	// DefaultRetrySleep is the wait between retries.
	DefaultRetrySleep = time.Second
)

// Config holds the client settings.
type Config struct {
	// PhoneNumberID is the Phone Number ID from Meta (WhatsApp > API Setup),
	// not the phone number itself. Required.
	PhoneNumberID string
	// AccessToken is a System User token (production) or a temporary token.
	// Required. It is redacted from fmt output, errors and logs.
	AccessToken string
	// To is the default recipient used by Client.Deliver when neither the
	// message nor the route names one. Optional.
	To string
	// Timeout is the total request timeout of the default HTTP client. Zero means 30s.
	Timeout time.Duration
	// ConnectTimeout is the connect timeout of the default HTTP client. Zero means 10s.
	ConnectTimeout time.Duration
	// RetryTimes is how many times a rate-limited answer (HTTP 429 or error
	// 130429) is retried. Zero means DefaultRetryTimes; a negative value
	// disables retries.
	RetryTimes int
	// RetrySleep is the wait between retries. Zero means DefaultRetrySleep.
	RetrySleep time.Duration
	// Proxy is an optional proxy URL for the default HTTP client.
	Proxy string
}

// Validate checks the config. The returned error wraps ErrInvalidConfig.
func (c Config) Validate() error {
	if strings.TrimSpace(c.AccessToken) == "" {
		return fmt.Errorf("%w: %w", ErrInvalidConfig, ErrMissingToken)
	}
	if strings.TrimSpace(c.PhoneNumberID) == "" {
		return fmt.Errorf("%w: %w", ErrInvalidConfig, ErrMissingPhoneNumberID)
	}
	if c.Timeout < 0 || c.ConnectTimeout < 0 || c.RetrySleep < 0 {
		return fmt.Errorf("%w: timeouts must not be negative", ErrInvalidConfig)
	}
	if c.Proxy != "" {
		if u, err := url.Parse(c.Proxy); err != nil || u.Host == "" {
			return fmt.Errorf("%w: invalid proxy URL", ErrInvalidConfig)
		}
	}

	return nil
}

// String redacts the access token.
func (c Config) String() string {
	token := "<unset>"
	if c.AccessToken != "" {
		token = "<redacted>"
	}

	return fmt.Sprintf("whatsapp.Config{PhoneNumberID:%q AccessToken:%s To:%q}", c.PhoneNumberID, token, c.To)
}

// GoString makes %#v redact the token too.
func (c Config) GoString() string { return c.String() }
