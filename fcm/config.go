package fcm

import (
	"fmt"
	"net/url"
	"time"
)

// DefaultBaseURL is the public FCM API base URL.
const DefaultBaseURL = "https://fcm.googleapis.com"

// DefaultMaxConcurrency is how many tokens SendMulticast sends to at the same time by default.
const DefaultMaxConcurrency = 20

// Config holds the settings of one Firebase project.
type Config struct {
	// ProjectID is the Firebase project id. Empty means the project_id of the
	// service account key.
	ProjectID string
	// CredentialsFile is the path of the service account JSON file.
	CredentialsFile string
	// CredentialsJSON is the service account JSON itself. It wins over
	// CredentialsFile and is redacted from fmt output.
	CredentialsJSON string
	// Timeout is the total request timeout of the default HTTP client. Zero means 30s.
	Timeout time.Duration
	// ConnectTimeout is the connect timeout of the default HTTP client. Zero means 10s.
	ConnectTimeout time.Duration
	// Proxy is an optional proxy URL for the default HTTP client.
	Proxy string
	// MaxConcurrency is how many tokens SendMulticast sends to at the same
	// time. Zero means [DefaultMaxConcurrency].
	MaxConcurrency int
}

// Validate checks the config. The returned error wraps ErrInvalidConfig.
func (c Config) Validate() error {
	if c.CredentialsJSON == "" && c.CredentialsFile == "" {
		return fmt.Errorf("%w: %w", ErrInvalidConfig, ErrMissingCredentials)
	}
	if c.Timeout < 0 || c.ConnectTimeout < 0 {
		return fmt.Errorf("%w: timeouts must not be negative", ErrInvalidConfig)
	}
	if c.MaxConcurrency < 0 {
		return fmt.Errorf("%w: MaxConcurrency must not be negative", ErrInvalidConfig)
	}
	if c.Proxy != "" {
		if u, err := url.Parse(c.Proxy); err != nil || u.Host == "" {
			return fmt.Errorf("%w: invalid proxy URL", ErrInvalidConfig)
		}
	}

	return nil
}

// String redacts the credentials.
func (c Config) String() string {
	credentials := "<unset>"
	switch {
	case c.CredentialsJSON != "":
		credentials = "<redacted>"
	case c.CredentialsFile != "":
		credentials = c.CredentialsFile
	}

	return fmt.Sprintf("fcm.Config{ProjectID:%q Credentials:%s}", c.ProjectID, credentials)
}

// GoString makes %#v redact the credentials too.
func (c Config) GoString() string { return c.String() }
