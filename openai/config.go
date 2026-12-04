package openai

import (
	"fmt"
	"log/slog"
	"strings"
	"time"
)

// DefaultBaseURL is the public OpenAI API.
const DefaultBaseURL = "https://api.openai.com/v1"

// Config holds the client settings, the equivalent of config/openai.php.
type Config struct {
	// APIKey is the API key (OPENAI_API_KEY). Required. It is never logged, is
	// redacted from fmt and slog output and never appears in errors.
	APIKey string
	// Organization is sent as OpenAI-Organization (OPENAI_ORGANIZATION).
	Organization string
	// Project is sent as OpenAI-Project (OPENAI_PROJECT).
	Project string
	// BaseURL is the API base URL (OPENAI_BASE_URL). A value without a scheme
	// gets https://. Empty means DefaultBaseURL.
	BaseURL string
	// Timeout is the total timeout of the default HTTP client (OPENAI_REQUEST_TIMEOUT). Zero means 30s.
	Timeout time.Duration
	// ConnectTimeout is the connect timeout of the default HTTP client. Zero means 10s.
	ConnectTimeout time.Duration
	// MaxRetries is how many times connection errors, 408, 409, 429 and 5xx
	// answers are retried. Zero means no retry.
	MaxRetries int
	// RetryDelay is the wait before the first retry; it doubles each time
	// unless the server sends Retry-After. Zero means 500ms.
	RetryDelay time.Duration
	// Headers are extra headers sent with every request.
	Headers map[string]string
}

// DefaultConfig returns a Config with the API key and the defaults of the
// PHP package: 30s timeout, 10s connect timeout, no retries.
func DefaultConfig(apiKey string) Config {
	return Config{
		APIKey:         apiKey,
		BaseURL:        DefaultBaseURL,
		Timeout:        30 * time.Second,
		ConnectTimeout: 10 * time.Second,
	}
}

// Validate checks the config. The returned error wraps ErrInvalidConfig.
func (c Config) Validate() error {
	if strings.TrimSpace(c.APIKey) == "" {
		return fmt.Errorf("%w: %w", ErrInvalidConfig, ErrMissingAPIKey)
	}
	if c.MaxRetries < 0 {
		return fmt.Errorf("%w: MaxRetries must not be negative", ErrInvalidConfig)
	}
	if _, err := c.baseURL(); err != nil {
		return err
	}

	return nil
}

func (c Config) baseURL() (string, error) {
	base := strings.TrimRight(strings.TrimSpace(c.BaseURL), "/")
	if base == "" {
		return DefaultBaseURL, nil
	}
	if !strings.Contains(base, "://") {
		base = "https://" + base
	}
	if !strings.HasPrefix(base, "https://") && !strings.HasPrefix(base, "http://") {
		return "", fmt.Errorf("%w: unsupported base URL scheme in %q", ErrInvalidConfig, base)
	}

	return base, nil
}

// String implements fmt.Stringer without the API key.
func (c Config) String() string {
	return fmt.Sprintf("openai.Config{APIKey:%s Organization:%q Project:%q BaseURL:%q}", redact(c.APIKey), c.Organization, c.Project, c.BaseURL)
}

// GoString implements fmt.GoStringer without the API key.
func (c Config) GoString() string { return c.String() }

// LogValue implements slog.LogValuer without the API key.
func (c Config) LogValue() slog.Value {
	return slog.GroupValue(
		slog.String("api_key", redact(c.APIKey)),
		slog.String("organization", c.Organization),
		slog.String("project", c.Project),
		slog.String("base_url", c.BaseURL),
	)
}

func redact(secret string) string {
	if secret == "" {
		return "<unset>"
	}

	return "<redacted>"
}
