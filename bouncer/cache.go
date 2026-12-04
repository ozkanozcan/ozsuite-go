package bouncer

import (
	"context"
	"sync"
)

// Cache is a string key-value store that never expires on its own. Bouncer
// keeps each authority's abilities and roles in it and invalidates them by
// changing a generation number, so it needs no tag support.
type Cache interface {
	Get(ctx context.Context, key string) (string, bool, error)
	Put(ctx context.Context, key, value string) error
	Forget(ctx context.Context, key string) error
}

// MemoryCache is a [Cache] in process memory.
type MemoryCache struct {
	mu     sync.Mutex
	values map[string]string
}

// NewMemoryCache returns an empty cache.
func NewMemoryCache() *MemoryCache { return &MemoryCache{values: map[string]string{}} }

// Get reads a value.
func (c *MemoryCache) Get(_ context.Context, key string) (string, bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	v, ok := c.values[key]
	return v, ok, nil
}

// Put stores a value.
func (c *MemoryCache) Put(_ context.Context, key, value string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.values[key] = value
	return nil
}

// Forget removes a value.
func (c *MemoryCache) Forget(_ context.Context, key string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.values, key)
	return nil
}
