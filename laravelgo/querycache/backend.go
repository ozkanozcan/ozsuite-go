package querycache

import (
	"context"
	"fmt"
	"time"

	"go.laravel.com/cache"
)

// forever is what "cached forever" means on the framework's stores: the cache
// API has no forever lifetime, so a result cached forever gets ten years.
const forever = 10 * 365 * 24 * time.Hour

// backend is a Laravel Go cache store as a core.Backend: memory, database,
// redis and failover stores all work. A nil named cache means the
// application's default store.
type backend struct {
	named *cache.Cache
}

// repository returns the backend of the named store, the configured store when
// name is empty, or the application's default store.
func repository(ctx context.Context, name string) (b *backend, err error) {
	if name == "" {
		name = configFrom(ctx).Store
	}
	if name == "" {
		return &backend{}, nil
	}
	defer func() {
		// Resolving the lazy cache from cache.Use panics for a store that is not defined.
		if r := recover(); r != nil {
			err = fmt.Errorf("querycache: cache store %q: %v", name, r)
		}
	}()
	return &backend{named: cache.Use(name).Resolve(ctx)}, nil
}

func (b *backend) Get(ctx context.Context, key string) (string, bool, error) {
	if b.named != nil {
		return b.named.Get[string](ctx, key)
	}
	return cache.Get[string](ctx, key)
}

func (b *backend) Put(ctx context.Context, key, value string, ttl time.Duration) error {
	if ttl <= 0 {
		ttl = forever
	}
	if b.named != nil {
		return b.named.Put(ctx, key, value, ttl)
	}
	return cache.Put(ctx, key, value, ttl)
}

func (b *backend) Forget(ctx context.Context, key string) (bool, error) {
	var (
		had bool
		err error
	)
	if b.named != nil {
		had, err = b.named.Has(ctx, key)
		if err == nil {
			err = b.named.Forget(ctx, key)
		}
		return had, err
	}
	had, err = cache.Has(ctx, key)
	if err == nil {
		err = cache.Forget(ctx, key)
	}
	return had, err
}
