package cloudflare

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// DefaultURL is Cloudflare's main URL (laravelcloudflare.url).
const DefaultURL = "https://www.cloudflare.com"

// maxBody caps an answer: the real lists are under 1 KiB.
const maxBody = 1 << 20

// Config says where the lists are fetched from.
type Config struct {
	// URL is Cloudflare's main URL. A trailing slash is optional.
	URL string
	// IPv4Path is the path of the IPv4 list (laravelcloudflare.ipv4-path).
	IPv4Path string
	// IPv6Path is the path of the IPv6 list (laravelcloudflare.ipv6-path).
	IPv6Path string
	// Timeout is the total request timeout of the default HTTP client. Zero means 10s.
	Timeout time.Duration
}

// DefaultConfig returns the settings of the PHP package: https://www.cloudflare.com,
// ips-v4 and ips-v6, and a 10 second timeout.
func DefaultConfig() Config {
	return Config{URL: DefaultURL, IPv4Path: "ips-v4", IPv6Path: "ips-v6", Timeout: 10 * time.Second}
}

// Validate checks the config. The returned error wraps ErrInvalidConfig.
func (c Config) Validate() error {
	parsed, err := url.Parse(c.URL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return fmt.Errorf("%w: URL %q must be an http or https URL", ErrInvalidConfig, c.URL)
	}
	if strings.TrimSpace(c.IPv4Path) == "" || strings.TrimSpace(c.IPv6Path) == "" {
		return fmt.Errorf("%w: IPv4Path and IPv6Path are required", ErrInvalidConfig)
	}
	if c.Timeout < 0 {
		return fmt.Errorf("%w: Timeout must not be negative", ErrInvalidConfig)
	}

	return nil
}

// Option customizes a Client.
type Option func(*Client)

// WithHTTPClient sets the HTTP client, for proxies and tests. The default has
// the Config's Timeout.
func WithHTTPClient(client *http.Client) Option {
	return func(c *Client) {
		if client != nil {
			c.http = client
		}
	}
}

// Client downloads Cloudflare's proxy lists, the counterpart of
// Monicahq\Cloudflare\CloudflareProxies. It is safe for concurrent use.
type Client struct {
	cfg  Config
	http *http.Client
}

// New builds a Client. The error wraps ErrInvalidConfig.
func New(cfg Config, opts ...Option) (*Client, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	if cfg.Timeout == 0 {
		cfg.Timeout = 10 * time.Second
	}

	client := &Client{cfg: cfg, http: &http.Client{Timeout: cfg.Timeout}}
	for _, opt := range opts {
		opt(client)
	}

	return client, nil
}

// Config returns the settings the client was built with.
func (c *Client) Config() Config { return c.cfg }

// Endpoint returns the URL of one list: the base URL with exactly one slash,
// then the path.
func (c *Client) Endpoint(path string) string {
	return strings.TrimRight(c.cfg.URL, "/") + "/" + strings.TrimLeft(path, "/")
}

// Load retrieves the proxy list as validated address/prefix lines, IPv4 first,
// then IPv6. Every failure wraps ErrLoad; a line that is not a network also
// wraps ErrInvalidRange.
func (c *Client) Load(ctx context.Context, version IPVersion) ([]string, error) {
	var proxies []string

	if version&IPv4 != 0 {
		lines, err := c.retrieve(ctx, c.cfg.IPv4Path)
		if err != nil {
			return nil, err
		}
		proxies = append(proxies, lines...)
	}
	if version&IPv6 != 0 {
		lines, err := c.retrieve(ctx, c.cfg.IPv6Path)
		if err != nil {
			return nil, err
		}
		proxies = append(proxies, lines...)
	}

	return proxies, nil
}

// LoadRanges is Load parsed into Ranges.
func (c *Client) LoadRanges(ctx context.Context, version IPVersion) (Ranges, error) {
	lines, err := c.Load(ctx, version)
	if err != nil {
		return Ranges{}, err
	}

	return ParseRanges(lines...)
}

func (c *Client) retrieve(ctx context.Context, path string) ([]string, error) {
	endpoint := c.Endpoint(path)

	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrLoad, err)
	}

	response, err := c.http.Do(request)
	if err != nil {
		// The error of net/http names the URL, which is public, so keep it.
		return nil, fmt.Errorf("%w: %w", ErrLoad, err)
	}
	defer func() { _ = response.Body.Close() }()

	if response.StatusCode < 200 || response.StatusCode > 299 {
		return nil, &StatusError{URL: endpoint, Status: response.StatusCode}
	}

	body, err := io.ReadAll(io.LimitReader(response.Body, maxBody))
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrLoad, err)
	}

	// The lines are returned as served (trimmed), like the PHP package, after checking each one.
	var lines []string
	for _, line := range strings.Split(string(body), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if _, err := parseNetwork(line); err != nil {
			return nil, fmt.Errorf("%w: %w", ErrLoad, err)
		}
		lines = append(lines, line)
	}

	return lines, nil
}
