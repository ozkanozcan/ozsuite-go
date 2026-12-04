package geocoder

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"go.laravel.com/cache"
)

// laravelCache stores results in a store of the application's cache: the
// default store, or the one named by GEOCODER_CACHE_STORE (the PHP package's
// geocoder.cache.store). Cache failures are logged and never fail a query. It
// needs a context that carries the application, as requests, jobs and
// commands do; any other context is a cache miss.
type laravelCache struct {
	store  string
	logger *slog.Logger
}

func (c laravelCache) target(ctx context.Context) *cache.Cache {
	if c.store == "" {
		return nil // the context functions use the default store
	}

	return cache.Named(ctx, c.store)
}

// Get implements the core Cache.
func (c laravelCache) Get(ctx context.Context, key string) (value string, ok bool) {
	defer c.recoverScope(ctx, &ok)

	var err error
	if named := c.target(ctx); named != nil {
		value, ok, err = named.Get[string](ctx, key)
	} else {
		value, ok, err = cache.Get[string](ctx, key)
	}
	if err != nil {
		c.logger.WarnContext(ctx, "geocoder cache read failed", "error", err)

		return "", false
	}

	return value, ok
}

// Set implements the core Cache.
func (c laravelCache) Set(ctx context.Context, key, value string, ttl time.Duration) {
	defer c.recoverScope(ctx, nil)

	var err error
	if named := c.target(ctx); named != nil {
		err = named.Put(ctx, key, value, ttl)
	} else {
		err = cache.Put(ctx, key, value, ttl)
	}
	if err != nil {
		c.logger.WarnContext(ctx, "geocoder cache write failed", "error", err)
	}
}

// Delete implements the core Cache.
func (c laravelCache) Delete(ctx context.Context, key string) {
	defer c.recoverScope(ctx, nil)

	var err error
	if named := c.target(ctx); named != nil {
		err = named.Forget(ctx, key)
	} else {
		err = cache.Forget(ctx, key)
	}
	if err != nil {
		c.logger.WarnContext(ctx, "geocoder cache delete failed", "error", err)
	}
}

// recoverScope turns the framework's "no application in this context" panic,
// and an undefined named store, into a cache miss, so a lookup from a plain
// context still works.
func (c laravelCache) recoverScope(ctx context.Context, ok *bool) {
	if r := recover(); r != nil {
		if ok != nil {
			*ok = false
		}
		c.logger.WarnContext(ctx, "geocoder cache skipped", "reason", fmt.Sprint(r))
	}
}
