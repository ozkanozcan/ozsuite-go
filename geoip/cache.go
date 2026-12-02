package geoip

import (
	"context"
	"sync"
	"time"
)

// Cache stores finished lookups. The client treats a cache as best effort: it
// has no error returns, so an implementation backed by a remote store should
// log its failures and report a miss.
//
// Implementations must be safe for concurrent use. Use MemoryCache in a single
// process, or implement Cache over Redis or a framework cache.
type Cache interface {
	// Get returns the stored location for key, if present and not expired.
	Get(ctx context.Context, key string) (Location, bool)
	// Set stores a location for ttl.
	Set(ctx context.Context, key string, location Location, ttl time.Duration)
}

// DefaultMemoryCacheSize is the entry limit of a MemoryCache created with a
// size of zero.
const DefaultMemoryCacheSize = 10000

// MemoryCache is an in-process Cache with per-entry expiry and a size limit.
// The zero value is not usable, create it with NewMemoryCache.
type MemoryCache struct {
	mu      sync.Mutex
	max     int
	now     func() time.Time
	entries map[string]memoryEntry
}

type memoryEntry struct {
	location Location
	expires  time.Time
}

// NewMemoryCache returns an empty cache that holds at most maxEntries
// locations (DefaultMemoryCacheSize when maxEntries is zero or negative).
// When it is full, expired entries are dropped first, then the entry that
// expires soonest.
func NewMemoryCache(maxEntries int) *MemoryCache {
	if maxEntries <= 0 {
		maxEntries = DefaultMemoryCacheSize
	}

	return &MemoryCache{max: maxEntries, now: time.Now, entries: make(map[string]memoryEntry)}
}

// Get implements Cache.
func (c *MemoryCache) Get(_ context.Context, key string) (Location, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()

	entry, ok := c.entries[key]
	if !ok {
		return Location{}, false
	}
	if !entry.expires.After(c.now()) {
		delete(c.entries, key)

		return Location{}, false
	}

	return entry.location, true
}

// Set implements Cache. A ttl of zero or less stores nothing.
func (c *MemoryCache) Set(_ context.Context, key string, location Location, ttl time.Duration) {
	if ttl <= 0 {
		return
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	now := c.now()
	if _, exists := c.entries[key]; !exists && len(c.entries) >= c.max {
		c.evict(now)
	}
	c.entries[key] = memoryEntry{location: location, expires: now.Add(ttl)}
}

// Len returns the number of stored entries, expired ones included.
func (c *MemoryCache) Len() int {
	c.mu.Lock()
	defer c.mu.Unlock()

	return len(c.entries)
}

// evict makes room for one entry. The caller holds the lock.
func (c *MemoryCache) evict(now time.Time) {
	var oldestKey string
	var oldest time.Time
	first := true

	for key, entry := range c.entries {
		if !entry.expires.After(now) {
			delete(c.entries, key)

			continue
		}
		if first || entry.expires.Before(oldest) {
			oldestKey, oldest, first = key, entry.expires, false
		}
	}

	if len(c.entries) >= c.max && !first {
		delete(c.entries, oldestKey)
	}
}
