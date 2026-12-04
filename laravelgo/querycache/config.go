package querycache

import (
	"context"
	"fmt"
	"time"

	core "github.com/ozkanozcan/ozsuite-go/querycache"
	laravel "go.laravel.com"
)

// Config is the application-wide query cache configuration, read from the
// environment by Register. The PHP package has no config file, so these are
// additions for Laravel Go. Change single fields with [Configure].
type Config struct {
	// Enabled turns query caching on (QUERY_CACHE_ENABLED, default true).
	// When false every query runs against the database, handy in tests.
	Enabled bool
	// Store is the cache store results go to, by name (QUERY_CACHE_STORE,
	// default: the application's default store).
	Store string
	// Prefix is the prefix of every cache key (QUERY_CACHE_PREFIX, default
	// "leqc").
	Prefix string
	// TTL is the lifetime that [Query.Cached] uses when a model sets none
	// (QUERY_CACHE_TTL in seconds, default 0 = cache nothing).
	TTL time.Duration
	// PlainKey keeps readable keys instead of hashed ones
	// (QUERY_CACHE_PLAIN_KEY, default false).
	PlainKey bool
}

// DefaultConfig returns the configuration used when no environment variable is
// set or the package is not installed.
func DefaultConfig() Config {
	return Config{Enabled: true, Prefix: core.DefaultPrefix}
}

// Service is the value Register adds to the application's services. Use
// [ServiceOf] to reach it.
type Service struct {
	// Config is the application-wide configuration.
	Config Config
}

// ServiceOf returns the Service installed on ctx's application. Like
// laravel.ServicesOf it panics when the package is not installed.
func ServiceOf(ctx context.Context) *Service {
	return laravel.ServicesOf[*Service](ctx)
}

// configFrom returns the installed configuration, or DefaultConfig when the
// package is not installed or ctx has no application.
func configFrom(ctx context.Context) (cfg Config) {
	defer func() {
		if recover() != nil {
			cfg = DefaultConfig()
		}
	}()
	return ServiceOf(ctx).Config
}

func (c Config) validate() error {
	if c.TTL < 0 {
		return fmt.Errorf("QUERY_CACHE_TTL must not be negative")
	}
	return nil
}
