package mollie

import (
	"strings"
	"time"
)

// APIURL is the Mollie API host. Endpoints live under /v2, OAuth under /oauth2.
const APIURL = "https://api.mollie.com"

// IsAccessToken reports whether a credential is an OAuth access token (access_...) rather than an
// API key (test_..., live_...), like the PHP SDK's TokenValidator::isAccessToken.
func IsAccessToken(token string) bool { return strings.HasPrefix(token, "access_") }

// Config is everything the client needs.
type Config struct {
	// Key is the API key or OAuth access token (MOLLIE_KEY).
	Key string
	// APIURL overrides the API host (default APIURL).
	APIURL string
	// Testmode sends testmode with every request; only access tokens need it. Nil sends nothing.
	Testmode *bool
	// DisableIdempotency stops the automatic Idempotency-Key on POST.
	DisableIdempotency bool
	// Retry is the retry policy (default DefaultRetryPolicy).
	Retry *RetryPolicy
	// Timeout is the total request timeout (default 30 s) of the default HTTP client.
	Timeout time.Duration
	// ConnectTimeout is the connect timeout (default 10 s) of the default HTTP client.
	ConnectTimeout time.Duration
	// SigningSecrets are the webhook signing secrets.
	SigningSecrets []string
	// VersionStrings are extra product tokens for the User-Agent.
	VersionStrings []string
}

// NewConfig returns a configuration with the PHP defaults for a key.
func NewConfig(key string) Config { return Config{Key: key} }

// String hides the secrets, so a configuration is safe to log.
func (c Config) String() string {
	return "mollie.Config{Key:" + redact(c.Key) + ", APIURL:" + c.APIURL + "}"
}

// GoString hides the secrets for %#v.
func (c Config) GoString() string { return c.String() }

func redact(secret string) string {
	if secret == "" {
		return "<empty>"
	}

	return "<redacted>"
}
