package avatar

import (
	"sync"
	"time"
)

// Cache stores rendered data URIs. MemoryCache is the default; the Laravel
// Go adapter reads and writes the framework cache through Base64 instead.
type Cache interface {
	// Get returns the cached value, if present and not expired.
	Get(key string) (string, bool)
	// Put stores a value. A ttl of zero keeps it forever.
	Put(key, value string, ttl time.Duration)
	// Forget removes one key.
	Forget(key string)
}

// MemoryCache is a process-local Cache with expiry. It is safe for
// concurrent use.
type MemoryCache struct {
	mu      sync.Mutex
	entries map[string]memoryEntry
}

type memoryEntry struct {
	value   string
	expires time.Time // zero means never
}

// NewMemoryCache returns an empty cache.
func NewMemoryCache() *MemoryCache { return &MemoryCache{entries: map[string]memoryEntry{}} }

// Get implements Cache.
func (c *MemoryCache) Get(key string) (string, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()

	e, ok := c.entries[key]
	if !ok {
		return "", false
	}

	if !e.expires.IsZero() && !e.expires.After(time.Now()) {
		delete(c.entries, key)

		return "", false
	}

	return e.value, true
}

// Put implements Cache.
func (c *MemoryCache) Put(key, value string, ttl time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()

	e := memoryEntry{value: value}
	if ttl > 0 {
		e.expires = time.Now().Add(ttl)
	}

	c.entries[key] = e
}

// Forget implements Cache.
func (c *MemoryCache) Forget(key string) {
	c.mu.Lock()
	defer c.mu.Unlock()

	delete(c.entries, key)
}

// Len returns how many entries are stored, expired ones included until read.
func (c *MemoryCache) Len() int {
	c.mu.Lock()
	defer c.mu.Unlock()

	return len(c.entries)
}
