package querycache_test

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	qc "github.com/ozkanozcan/ozsuite-go/querycache"
)

var ctx = context.Background()

func key(sql string) qc.Key { return qc.Key{Connection: "app", Method: "get", SQL: sql} }

// run counts how often the "database" was hit.
func run(t *testing.T, c *qc.Cache, k qc.Key, calls *atomic.Int32) []string {
	t.Helper()
	v, err := qc.Remember(ctx, c, k, func(context.Context) ([]string, error) {
		n := calls.Add(1)
		return []string{"row-" + string(rune('0'+n))}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func eq(t *testing.T, got []string, want ...string) {
	t.Helper()
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestCachedQueryRunsOnce(t *testing.T) {
	c := qc.New(qc.NewMemoryBackend()).CacheFor(qc.Seconds(60))
	var calls atomic.Int32
	eq(t, run(t, c, key("select 1"), &calls), "row-1")
	eq(t, run(t, c, key("select 1"), &calls), "row-1")
	if calls.Load() != 1 {
		t.Fatalf("calls = %d", calls.Load())
	}
}

func TestNewCacheDoesNotCacheUntilItHasALifetime(t *testing.T) {
	b := qc.NewMemoryBackend()
	c := qc.New(b)
	var calls atomic.Int32
	if !c.ShouldAvoidCache() {
		t.Fatal("should avoid")
	}
	run(t, c, key("q"), &calls)
	run(t, c, key("q"), &calls)
	if calls.Load() != 2 || b.Len() != 0 {
		t.Fatalf("calls = %d, len = %d", calls.Load(), b.Len())
	}
	if c.CacheFor(qc.Seconds(1)).ShouldAvoidCache() {
		t.Fatal("still avoiding")
	}
}

func TestDontCacheAndTurnBackOn(t *testing.T) {
	var calls atomic.Int32
	c := qc.New(qc.NewMemoryBackend()).CacheFor(qc.Seconds(60)).DontCache()
	run(t, c, key("q"), &calls)
	run(t, c, key("q"), &calls)
	if calls.Load() != 2 {
		t.Fatalf("calls = %d", calls.Load())
	}
	c = c.CacheFor(qc.Seconds(60))
	run(t, c, key("q"), &calls)
	run(t, c, key("q"), &calls)
	if calls.Load() != 3 {
		t.Fatalf("calls = %d", calls.Load())
	}
	run(t, c.AvoidCache(true), key("q"), &calls)
	if calls.Load() != 4 {
		t.Fatalf("calls = %d", calls.Load())
	}
}

func TestOptionMethodsDoNotChangeTheReceiver(t *testing.T) {
	base := qc.New(qc.NewMemoryBackend())
	_ = base.CacheFor(qc.Seconds(5)).CacheTags("a").CachePrefix("p")
	if !base.ShouldAvoidCache() || len(base.GetCacheTags()) != 0 || base.GetCachePrefix() != qc.DefaultPrefix {
		t.Fatal("receiver was modified")
	}
}

func TestDifferentKeysAreDifferentEntries(t *testing.T) {
	c := qc.New(qc.NewMemoryBackend()).CacheFor(qc.Seconds(60))
	var calls atomic.Int32
	keys := []qc.Key{
		key("select a"), key("select b"),
		{Connection: "app", Method: "get", SQL: "select a", Bindings: []string{"1"}},
		{Connection: "other", Method: "get", SQL: "select a"},
		{Connection: "app", Method: "first", SQL: "select a"},
	}
	for _, k := range keys {
		run(t, c, k, &calls)
	}
	if calls.Load() != 5 {
		t.Fatalf("calls = %d", calls.Load())
	}
}

func TestEntryExpires(t *testing.T) {
	c := qc.New(qc.NewMemoryBackend()).CacheFor(qc.For(40 * time.Millisecond))
	var calls atomic.Int32
	run(t, c, key("q"), &calls)
	run(t, c, key("q"), &calls)
	if calls.Load() != 1 {
		t.Fatal("not cached")
	}
	time.Sleep(80 * time.Millisecond)
	eq(t, run(t, c, key("q"), &calls), "row-2")
}

func TestMomentsZeroAndForever(t *testing.T) {
	var calls atomic.Int32
	later := qc.New(qc.NewMemoryBackend()).CacheFor(qc.Until(time.Now().Add(time.Minute)))
	run(t, later, key("q"), &calls)
	run(t, later, key("q"), &calls)
	if calls.Load() != 1 {
		t.Fatal("moment not cached")
	}
	b := qc.NewMemoryBackend()
	for _, l := range []qc.Lifetime{qc.Until(time.Now().Add(-time.Second)), qc.Seconds(0)} {
		c := qc.New(b).CacheFor(l)
		run(t, c, key("q"), &calls)
		run(t, c, key("q"), &calls)
	}
	if calls.Load() != 5 || b.Len() != 0 {
		t.Fatalf("calls = %d len = %d", calls.Load(), b.Len())
	}
	if qc.Minutes(2) != qc.Seconds(120) || qc.Hours(1) != qc.Seconds(3600) || qc.Days(1) != qc.Seconds(86400) {
		t.Fatal("helpers")
	}
	f := qc.New(qc.NewMemoryBackend()).CacheForever()
	if !f.GetCacheFor().IsForever() {
		t.Fatal("not forever")
	}
	calls.Store(0)
	run(t, f, key("q"), &calls)
	run(t, f, key("q"), &calls)
	if calls.Load() != 1 {
		t.Fatal("forever not cached")
	}
}

func TestFlushingATag(t *testing.T) {
	b := qc.NewMemoryBackend()
	posts := qc.New(b).CacheFor(qc.Seconds(60)).CacheBaseTags("posts")
	users := qc.New(b).CacheFor(qc.Seconds(60)).CacheBaseTags("users")
	var calls atomic.Int32
	run(t, posts, key("p"), &calls)
	run(t, users, key("u"), &calls)
	if n, err := posts.FlushQueryCache(ctx, "posts"); err != nil || n != 1 {
		t.Fatal(n, err)
	}
	run(t, posts, key("p"), &calls)
	run(t, users, key("u"), &calls)
	if calls.Load() != 3 {
		t.Fatalf("calls = %d", calls.Load())
	}
}

func TestFlushWithoutTagsUsesBaseTags(t *testing.T) {
	c := qc.New(qc.NewMemoryBackend()).CacheFor(qc.Seconds(60)).CacheBaseTags("posts", "all")
	var calls atomic.Int32
	run(t, c, key("q"), &calls)
	if n, _ := c.FlushQueryCache(ctx); n != 2 {
		t.Fatalf("n = %d", n)
	}
	run(t, c, key("q"), &calls)
	if calls.Load() != 2 {
		t.Fatal("not flushed")
	}
}

func TestTwoTagsDieWhenEitherIsFlushed(t *testing.T) {
	c := qc.New(qc.NewMemoryBackend()).CacheFor(qc.Seconds(60)).CacheBaseTags("posts").CacheTags("featured")
	var calls atomic.Int32
	run(t, c, key("q"), &calls)
	_ = c.FlushQueryCacheWithTag(ctx, "featured")
	run(t, c, key("q"), &calls)
	_ = c.FlushQueryCacheWithTag(ctx, "posts")
	run(t, c, key("q"), &calls)
	_ = c.FlushQueryCacheWithTag(ctx, "comments")
	run(t, c, key("q"), &calls)
	if calls.Load() != 3 {
		t.Fatalf("calls = %d", calls.Load())
	}
}

func TestTagOrderAndDuplicatesDoNotChangeTheEntry(t *testing.T) {
	b := qc.NewMemoryBackend()
	a := qc.New(b).CacheFor(qc.Seconds(60)).CacheTags("x", "y")
	d := qc.New(b).CacheFor(qc.Seconds(60)).CacheTags("y").AppendCacheTags("x", "y")
	if got := d.GetCacheTags(); len(got) != 2 || got[0] != "y" || got[1] != "x" {
		t.Fatalf("tags = %v", got)
	}
	var calls atomic.Int32
	run(t, a, key("q"), &calls)
	run(t, d, key("q"), &calls)
	if calls.Load() != 1 {
		t.Fatal("different entries")
	}
}

func TestTaggedAndUntaggedAreSeparate(t *testing.T) {
	b := qc.NewMemoryBackend()
	tagged := qc.New(b).CacheFor(qc.Seconds(60)).CacheTags("posts")
	plain := qc.New(b).CacheFor(qc.Seconds(60))
	var calls atomic.Int32
	run(t, tagged, key("q"), &calls)
	run(t, plain, key("q"), &calls)
	_, _ = tagged.FlushQueryCache(ctx, "posts")
	run(t, plain, key("q"), &calls)
	if calls.Load() != 2 {
		t.Fatalf("calls = %d", calls.Load())
	}
}

func TestFlushDuringTheQueryKeepsStaleResultOut(t *testing.T) {
	c := qc.New(qc.NewMemoryBackend()).CacheFor(qc.Seconds(60)).CacheBaseTags("posts")
	v, err := qc.Remember(ctx, c, key("q"), func(ctx context.Context) ([]string, error) {
		_, err := c.FlushQueryCache(ctx)
		return []string{"stale"}, err
	})
	if err != nil {
		t.Fatal(err)
	}
	eq(t, v, "stale")
	var calls atomic.Int32
	eq(t, run(t, c, key("q"), &calls), "row-1")
}

func TestPrefixChangesKeyButNotTags(t *testing.T) {
	b := qc.NewMemoryBackend()
	one := qc.New(b).CacheFor(qc.Seconds(60)).CachePrefix("one").CacheTags("posts")
	two := qc.New(b).CacheFor(qc.Seconds(60)).CachePrefix("two").CacheTags("posts")
	var calls atomic.Int32
	run(t, one, key("q"), &calls)
	run(t, two, key("q"), &calls)
	if calls.Load() != 2 || !strings.HasPrefix(one.GetCacheKey(key("q")), "one:") {
		t.Fatal("prefix")
	}
	_, _ = one.FlushQueryCache(ctx, "posts")
	run(t, one, key("q"), &calls)
	run(t, two, key("q"), &calls)
	if calls.Load() != 4 {
		t.Fatalf("calls = %d", calls.Load())
	}
}

func TestPlainAndHashedKeys(t *testing.T) {
	k := qc.Key{Connection: "app", Method: "get", SQL: "select * from posts", Bindings: []string{"7"}}
	plain := qc.New(qc.NewMemoryBackend()).CacheFor(qc.Seconds(60)).WithPlainKey(true)
	hashed := qc.New(qc.NewMemoryBackend()).CacheFor(qc.Seconds(60))
	if !plain.ShouldUsePlainKey() || hashed.ShouldUsePlainKey() {
		t.Fatal("flags")
	}
	if got := plain.GetCacheKey(k); got != `leqc:app|get||select * from posts|["7"]|` {
		t.Fatalf("plain = %q", got)
	}
	if len(hashed.GetCacheKey(k)) != len("leqc:")+64 {
		t.Fatal("hashed length")
	}
}

// The same vectors as the Rust crate laravel-query-cache.
func TestHashVectors(t *testing.T) {
	if got := (qc.Key{Connection: "app", Method: "get", SQL: "select 1"}).Hashed(); got != "3fb4d83b34afa08f1a56344aec00ee109b52e92fd0f2669d7fae3dd5ef13bb28" {
		t.Fatalf("hash = %s", got)
	}
	k := qc.Key{Connection: "app", Method: "get", ID: "7", SQL: "select * from posts", Bindings: []string{"1", "x"}, Appends: "p=2"}
	if got := k.Hashed(); got != "e44e1866827c6c00c1c3fae3c50ecb31a4b43cb87ee18ba41d022d9d350f6fde" {
		t.Fatalf("hash = %s", got)
	}
	seen := map[string]bool{}
	for _, v := range []qc.Key{
		{Connection: "app", Method: "get", SQL: "select 1"},
		{Connection: "app2", Method: "get", SQL: "select 1"},
		{Connection: "app", Method: "first", SQL: "select 1"},
		{Connection: "app", Method: "get", SQL: "select 2"},
		{Connection: "app", Method: "get", SQL: "select 1", ID: "1"},
		{Connection: "app", Method: "get", SQL: "select 1", Bindings: []string{"1"}},
		{Connection: "app", Method: "get", SQL: "select 1", Appends: "a"},
		{Connection: "ab", Method: "c"},
		{Connection: "a", Method: "bc"},
		{Bindings: []string{"a", "b"}},
		{Bindings: []string{"ab"}},
	} {
		h := v.Hashed()
		if seen[h] {
			t.Fatalf("collision for %+v", v)
		}
		seen[h] = true
	}
}

func TestNilResultIsCached(t *testing.T) {
	c := qc.New(qc.NewMemoryBackend()).CacheFor(qc.Seconds(60))
	var calls atomic.Int32
	for range 3 {
		v, err := qc.Remember(ctx, c, key("q"), func(context.Context) (*string, error) {
			calls.Add(1)
			return nil, nil
		})
		if err != nil || v != nil {
			t.Fatal(v, err)
		}
	}
	if calls.Load() != 1 {
		t.Fatalf("calls = %d", calls.Load())
	}
}

func TestUnreadableValueIsReplaced(t *testing.T) {
	b := qc.NewMemoryBackend()
	c := qc.New(b).CacheFor(qc.Seconds(60)).WithPlainKey(true)
	_ = b.Put(ctx, c.GetCacheKey(key("q")), "not json", 0)
	var calls atomic.Int32
	eq(t, run(t, c, key("q"), &calls), "row-1")
	eq(t, run(t, c, key("q"), &calls), "row-1")
	if calls.Load() != 1 {
		t.Fatal("not replaced")
	}
}

func TestCallbackErrorIsReturnedAndNotCached(t *testing.T) {
	b := qc.NewMemoryBackend()
	c := qc.New(b).CacheFor(qc.Seconds(60))
	boom := errors.New("boom")
	_, err := qc.Remember(ctx, c, key("q"), func(context.Context) ([]string, error) { return nil, boom })
	if !errors.Is(err, boom) || b.Len() != 0 {
		t.Fatal(err, b.Len())
	}
}

func TestForgetRemovesOneEntry(t *testing.T) {
	c := qc.New(qc.NewMemoryBackend()).CacheFor(qc.Seconds(60)).CacheBaseTags("posts")
	var calls atomic.Int32
	run(t, c, key("a"), &calls)
	run(t, c, key("b"), &calls)
	if ok, _ := c.Forget(ctx, key("a")); !ok {
		t.Fatal("not forgotten")
	}
	if ok, _ := c.Forget(ctx, key("a")); ok {
		t.Fatal("forgotten twice")
	}
	run(t, c, key("a"), &calls)
	run(t, c, key("b"), &calls)
	if calls.Load() != 3 {
		t.Fatalf("calls = %d", calls.Load())
	}
}

type broken struct{}

func (broken) Get(context.Context, string) (string, bool, error) {
	return "", false, errors.New("connection refused")
}
func (broken) Put(context.Context, string, string, time.Duration) error {
	return errors.New("connection refused")
}
func (broken) Forget(context.Context, string) (bool, error) {
	return false, errors.New("connection refused")
}

func TestFailingBackendFailsTheQuery(t *testing.T) {
	c := qc.New(broken{}).CacheFor(qc.Seconds(60))
	_, err := qc.Remember(ctx, c, key("q"), func(context.Context) ([]string, error) { return []string{"secret-value"}, nil })
	if err == nil || err.Error() != "connection refused" {
		t.Fatal(err)
	}
}

func TestGetters(t *testing.T) {
	c := qc.New(nil).CacheFor(qc.Minutes(5)).CacheTags("a").AppendCacheTags("b").CacheBaseTags("base").CachePrefix("p")
	if c.GetCacheFor() != qc.Minutes(5) || c.GetCachePrefix() != "p" {
		t.Fatal("getters")
	}
	if got := strings.Join(c.EffectiveTags(), ","); got != "a,b,base" {
		t.Fatal(got)
	}
	if strings.Join(c.GetCacheTags(), ",") != "a,b" || strings.Join(c.GetCacheBaseTags(), ",") != "base" {
		t.Fatal("tags")
	}
	// A cache without a backend never caches and never fails.
	var calls atomic.Int32
	run(t, c, key("q"), &calls)
	run(t, c, key("q"), &calls)
	if calls.Load() != 2 {
		t.Fatal("nil backend cached")
	}
}
