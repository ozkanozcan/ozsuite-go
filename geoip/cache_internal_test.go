package geoip

import (
	"context"
	"sync"
	"testing"
	"time"
)

func TestMemoryCacheExpiry(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	c := NewMemoryCache(10)
	c.now = func() time.Time { return now }
	ctx := context.Background()

	c.Set(ctx, "a", Location{City: "A"}, time.Minute)
	if loc, ok := c.Get(ctx, "a"); !ok || loc.City != "A" {
		t.Fatalf("Get = %+v, %v", loc, ok)
	}

	now = now.Add(59 * time.Second)
	if _, ok := c.Get(ctx, "a"); !ok {
		t.Fatal("the entry should still be fresh")
	}

	now = now.Add(2 * time.Second)
	if _, ok := c.Get(ctx, "a"); ok {
		t.Fatal("the entry should have expired")
	}
	if c.Len() != 0 {
		t.Fatalf("an expired entry should be removed on read, Len = %d", c.Len())
	}
}

func TestMemoryCacheZeroTTLStoresNothing(t *testing.T) {
	c := NewMemoryCache(0)
	c.Set(context.Background(), "a", Location{City: "A"}, 0)
	c.Set(context.Background(), "b", Location{City: "B"}, -time.Second)

	if c.Len() != 0 {
		t.Fatalf("Len = %d, want 0", c.Len())
	}
	if c.max != DefaultMemoryCacheSize {
		t.Fatalf("max = %d, want the default", c.max)
	}
}

func TestMemoryCacheBound(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	c := NewMemoryCache(2)
	c.now = func() time.Time { return now }
	ctx := context.Background()

	c.Set(ctx, "soon", Location{City: "1"}, time.Minute)
	c.Set(ctx, "later", Location{City: "2"}, time.Hour)
	c.Set(ctx, "third", Location{City: "3"}, time.Hour) // full: drops the entry that expires first

	if c.Len() != 2 {
		t.Fatalf("Len = %d, want 2", c.Len())
	}
	if _, ok := c.Get(ctx, "soon"); ok {
		t.Error("the soonest-expiring entry should have been evicted")
	}
	for _, key := range []string{"later", "third"} {
		if _, ok := c.Get(ctx, key); !ok {
			t.Errorf("%s should be kept", key)
		}
	}

	// Overwriting an existing key never evicts.
	c.Set(ctx, "later", Location{City: "2b"}, time.Hour)
	if loc, ok := c.Get(ctx, "third"); !ok || loc.City != "3" {
		t.Error("overwriting must not evict another entry")
	}

	// Expired entries are dropped before live ones.
	now = now.Add(2 * time.Hour)
	c.Set(ctx, "fresh", Location{City: "F"}, time.Hour)
	if c.Len() != 1 {
		t.Errorf("Len = %d, want 1 after expired entries are dropped", c.Len())
	}
}

func TestMemoryCacheConcurrent(t *testing.T) {
	c := NewMemoryCache(50)

	var wg sync.WaitGroup
	for i := range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()

			for j := range 200 {
				key := string(rune('a' + (i+j)%26))
				c.Set(context.Background(), key, Location{City: key}, time.Minute)
				c.Get(context.Background(), key)
			}
		}()
	}
	wg.Wait()
}
