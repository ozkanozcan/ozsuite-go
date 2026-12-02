package geoip

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	core "github.com/ozkanozcan/ozsuite-go/geoip"
	"go.laravel.com/cache"
)

// laravelCache stores lookups in the application's default cache store (the
// CACHE_STORE the application configured). Cache failures are logged and
// never fail a lookup. It needs a context that carries the application, as
// requests, jobs and commands do; any other context is a cache miss.
type laravelCache struct {
	logger *slog.Logger
}

// Get implements core.Cache.
func (c laravelCache) Get(ctx context.Context, key string) (loc core.Location, ok bool) {
	defer c.recoverScope(ctx, &ok)

	loc, ok, err := cache.Get[core.Location](ctx, key)
	if err != nil {
		c.logger.WarnContext(ctx, "geoip cache read failed", "error", err)

		return core.Location{}, false
	}

	return loc, ok
}

// Set implements core.Cache.
func (c laravelCache) Set(ctx context.Context, key string, loc core.Location, ttl time.Duration) {
	defer c.recoverScope(ctx, nil)

	if err := cache.Put(ctx, key, loc, ttl); err != nil {
		c.logger.WarnContext(ctx, "geoip cache write failed", "error", err)
	}
}

// recoverScope turns the framework's "no application in this context" panic
// into a cache miss, so a lookup from a plain context still works.
func (c laravelCache) recoverScope(ctx context.Context, ok *bool) {
	if r := recover(); r != nil {
		if ok != nil {
			*ok = false
		}
		c.logger.WarnContext(ctx, "geoip cache skipped: the context carries no application", "panic", fmt.Sprint(r))
	}
}
