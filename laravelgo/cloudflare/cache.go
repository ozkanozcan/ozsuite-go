package cloudflare

import (
	"context"
	"time"

	"go.laravel.com/cache"
)

func cachePut(ctx context.Context, key string, value []string, ttl time.Duration) error {
	return cache.Put(ctx, key, value, ttl)
}

func cacheGet(ctx context.Context, key string) ([]string, bool, error) {
	return cache.Get[[]string](ctx, key)
}
