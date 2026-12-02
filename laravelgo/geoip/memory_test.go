package geoip_test

import (
	"context"
	"sync"
	"time"

	"github.com/ozkanozcan/ozsuite-go/laravelgo/geoip"
)

// memory is a tiny Cache that counts its entries.
type memory struct {
	mu      sync.Mutex
	entries map[string]geoip.Location
}

func newMemory() *memory { return &memory{entries: map[string]geoip.Location{}} }

func (m *memory) Get(_ context.Context, key string) (geoip.Location, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	loc, ok := m.entries[key]

	return loc, ok
}

func (m *memory) Set(_ context.Context, key string, loc geoip.Location, _ time.Duration) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.entries[key] = loc
}

func (m *memory) Len() int {
	m.mu.Lock()
	defer m.mu.Unlock()

	return len(m.entries)
}
