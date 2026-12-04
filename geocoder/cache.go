package geocoder

import (
	"context"
	"sync"
	"time"
)

// Cache stores finished queries as JSON text. The geocoder treats a cache as
// best effort: it has no error returns, so an implementation backed by a
// remote store should log its failures and report a miss.
//
// Implementations must be safe for concurrent use. Use MemoryCache in a
// single process, or implement Cache over Redis or a framework cache.
type Cache interface {
	// Get returns the stored value for key, if present and not expired.
	Get(ctx context.Context, key string) (string, bool)
	// Set stores a value for ttl.
	Set(ctx context.Context, key, value string, ttl time.Duration)
	// Delete removes a value.
	Delete(ctx context.Context, key string)
}

// DefaultMemoryCacheSize is the entry limit of a MemoryCache created with a
// size of zero.
const DefaultMemoryCacheSize = 10000

// MemoryCache is an in-process Cache with per-entry expiry and a size limit.
// Create it with NewMemoryCache.
type MemoryCache struct {
	mu      sync.Mutex
	max     int
	now     func() time.Time
	entries map[string]memoryEntry
}

type memoryEntry struct {
	value   string
	expires time.Time
}

// NewMemoryCache returns an empty cache that holds at most maxEntries values
// (DefaultMemoryCacheSize when maxEntries is zero or negative). When it is
// full, expired entries are dropped first, then the entry that expires soonest.
func NewMemoryCache(maxEntries int) *MemoryCache {
	if maxEntries <= 0 {
		maxEntries = DefaultMemoryCacheSize
	}

	return &MemoryCache{max: maxEntries, now: time.Now, entries: make(map[string]memoryEntry)}
}

// Get implements Cache.
func (c *MemoryCache) Get(_ context.Context, key string) (string, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()

	entry, ok := c.entries[key]
	if !ok {
		return "", false
	}
	if !entry.expires.After(c.now()) {
		delete(c.entries, key)

		return "", false
	}

	return entry.value, true
}

// Set implements Cache.
func (c *MemoryCache) Set(_ context.Context, key, value string, ttl time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if _, exists := c.entries[key]; !exists && len(c.entries) >= c.max {
		c.evict()
	}
	c.entries[key] = memoryEntry{value: value, expires: c.now().Add(ttl)}
}

// Delete implements Cache.
func (c *MemoryCache) Delete(_ context.Context, key string) {
	c.mu.Lock()
	defer c.mu.Unlock()

	delete(c.entries, key)
}

// Len returns the number of stored entries, expired ones included until read.
func (c *MemoryCache) Len() int {
	c.mu.Lock()
	defer c.mu.Unlock()

	return len(c.entries)
}

// evict makes room: expired entries go first, then the one expiring soonest.
func (c *MemoryCache) evict() {
	now := c.now()
	var oldestKey string
	var oldest time.Time
	for k, e := range c.entries {
		if !e.expires.After(now) {
			delete(c.entries, k)
		} else if oldestKey == "" || e.expires.Before(oldest) {
			oldestKey, oldest = k, e.expires
		}
	}
	if len(c.entries) >= c.max && oldestKey != "" {
		delete(c.entries, oldestKey)
	}
}
