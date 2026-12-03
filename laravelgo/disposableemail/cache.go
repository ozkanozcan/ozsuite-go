package disposableemail

import (
	"context"
	"fmt"
	"log/slog"

	"go.laravel.com/cache"
)

// The list is cached under CacheKey and its version under CacheKey+":version".
// The version is tiny, so a process can tell cheaply whether another process
// (the disposable:update command) published a new list. Cache failures are
// logged and never fail a validation: the list then comes from storage. A
// context without an application (the framework panics for it) is a cache miss.

func versionKey(cfg *Config) string { return cfg.CacheKey + ":version" }

// named returns the configured store, nil for the application's default store.
func named(ctx context.Context, cfg *Config) *cache.Cache {
	if cfg.CacheStore == "" || cfg.CacheStore == "default" {
		return nil
	}

	return cache.Named(ctx, cfg.CacheStore)
}

func cacheGet[T any](ctx context.Context, cfg *Config, key string) (value T, ok bool) {
	defer recoverScope(ctx, &ok)

	var err error
	if c := named(ctx, cfg); c != nil {
		value, ok, err = c.Get[T](ctx, key)
	} else {
		value, ok, err = cache.Get[T](ctx, key)
	}
	if err != nil {
		slog.WarnContext(ctx, "disposableemail: cache read failed", "error", err)
		var zero T

		return zero, false
	}

	return value, ok
}

func cachePut(ctx context.Context, cfg *Config, key string, value any) (ok bool) {
	defer recoverScope(ctx, &ok)

	var err error
	if c := named(ctx, cfg); c != nil {
		err = c.Put(ctx, key, value, cfg.CacheTTL)
	} else {
		err = cache.Put(ctx, key, value, cfg.CacheTTL)
	}
	if err != nil {
		slog.WarnContext(ctx, "disposableemail: cache write failed", "error", err)

		return false
	}

	return true
}

func cacheForgetKey(ctx context.Context, cfg *Config, key string) {
	defer recoverScope(ctx, nil)

	var err error
	if c := named(ctx, cfg); c != nil {
		err = c.Forget(ctx, key)
	} else {
		err = cache.Forget(ctx, key)
	}
	if err != nil {
		slog.WarnContext(ctx, "disposableemail: cache delete failed", "error", err)
	}
}

func recoverScope(ctx context.Context, ok *bool) {
	if r := recover(); r != nil {
		if ok != nil {
			*ok = false
		}
		slog.WarnContext(ctx, "disposableemail: cache skipped", "panic", fmt.Sprint(r))
	}
}

// cacheVersion returns the cached list's version.
func (p *Package) cacheVersion(ctx context.Context, cfg *Config) (string, bool) {
	v, ok := cacheGet[string](ctx, cfg, versionKey(cfg))

	return v, ok && v != ""
}

// cacheLoad returns the cached list and its version, or nil when either is
// missing or the list is empty.
func (p *Package) cacheLoad(ctx context.Context, cfg *Config) ([]string, string) {
	v, ok := p.cacheVersion(ctx, cfg)
	if !ok {
		return nil, ""
	}
	list, ok := cacheGet[[]string](ctx, cfg, cfg.CacheKey)
	if !ok || len(list) == 0 {
		return nil, ""
	}

	return list, v
}

// cacheStore publishes a list and returns the version to track. It returns the
// given version unchanged when the cache is unusable.
func (p *Package) cacheStore(ctx context.Context, cfg *Config, list []string, version string) string {
	if cachePut(ctx, cfg, cfg.CacheKey, list) {
		cachePut(ctx, cfg, versionKey(cfg), version)
	}

	return version
}

// cacheForget removes the cached list so the next load republishes it.
func (p *Package) cacheForget(ctx context.Context, cfg *Config) {
	if !cfg.CacheEnabled {
		return
	}
	cacheForgetKey(ctx, cfg, versionKey(cfg))
	cacheForgetKey(ctx, cfg, cfg.CacheKey)
}
