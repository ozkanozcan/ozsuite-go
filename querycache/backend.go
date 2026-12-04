package querycache

import (
	"context"
	"sync"
	"time"
)

// Backend is a cache that keeps strings by key. Implement it for your own
// cache, or use [MemoryBackend]. The Laravel Go adapter implements it on the
// framework's cache stores.
//
// A Backend does not need to know about tags: [Cache] emulates them with
// namespace keys.
type Backend interface {
	// Get returns the value of key and whether it exists and has not expired.
	Get(ctx context.Context, key string) (string, bool, error)
	// Put stores a value. A ttl of zero keeps it until it is forgotten.
	Put(ctx context.Context, key, value string, ttl time.Duration) error
	// Forget removes a key and reports whether it had a value.
	Forget(ctx context.Context, key string) (bool, error)
}

// MemoryBackend is a process-local [Backend] with expiry, for tests and plain
// programs. It is safe for concurrent use.
type MemoryBackend struct {
	mu      sync.Mutex
	entries map[string]memoryEntry
	now     func() time.Time
}

type memoryEntry struct {
	value   string
	expires time.Time // zero: never
}

// NewMemoryBackend returns an empty MemoryBackend.
func NewMemoryBackend() *MemoryBackend {
	return &MemoryBackend{entries: map[string]memoryEntry{}, now: time.Now}
}

func (m *MemoryBackend) live(e memoryEntry) bool {
	return e.expires.IsZero() || e.expires.After(m.now())
}

// Get implements [Backend].
func (m *MemoryBackend) Get(_ context.Context, key string) (string, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	e, ok := m.entries[key]
	if ok && !m.live(e) {
		delete(m.entries, key)
		return "", false, nil
	}
	return e.value, ok, nil
}

// Put implements [Backend].
func (m *MemoryBackend) Put(_ context.Context, key, value string, ttl time.Duration) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	e := memoryEntry{value: value}
	if ttl > 0 {
		e.expires = m.now().Add(ttl)
	}
	m.entries[key] = e
	return nil
}

// Forget implements [Backend].
func (m *MemoryBackend) Forget(_ context.Context, key string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	e, ok := m.entries[key]
	delete(m.entries, key)
	return ok && m.live(e), nil
}

// Len returns the number of entries that have not expired.
func (m *MemoryBackend) Len() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	n := 0
	for _, e := range m.entries {
		if m.live(e) {
			n++
		}
	}
	return n
}

// Clear removes every entry.
func (m *MemoryBackend) Clear() {
	m.mu.Lock()
	defer m.mu.Unlock()
	clear(m.entries)
}
