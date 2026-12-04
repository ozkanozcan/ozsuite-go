package querycache

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"slices"
	"strings"
	"time"
)

// DefaultPrefix is the prefix of every cache key, "leqc" like the PHP package.
const DefaultPrefix = "leqc"

// Cache holds the caching options of one query and the [Backend] that stores
// its results: the counterpart of the QueryCacheModule trait. The option
// methods return a modified copy, so a Cache can be shared and extended.
//
// A new Cache does not cache until [Cache.CacheFor] or [Cache.CacheForever]
// is called, like the PHP builder.
type Cache struct {
	backend  Backend
	lifetime Lifetime
	tags     []string
	baseTags []string
	prefix   string
	plainKey bool
	avoid    bool
	now      func() time.Time
}

// New returns a Cache on backend. A nil backend is allowed for a Cache that
// only carries options (see [Cache.WithBackend]).
func New(backend Backend) *Cache {
	return &Cache{backend: backend, prefix: DefaultPrefix, avoid: true, now: time.Now}
}

func (c *Cache) copy() *Cache {
	n := *c
	n.tags = slices.Clone(c.tags)
	n.baseTags = slices.Clone(c.baseTags)
	return &n
}

// WithBackend returns the options on another backend.
func (c *Cache) WithBackend(b Backend) *Cache {
	n := c.copy()
	n.backend = b
	return n
}

// CacheFor caches the result for l (cacheFor()).
func (c *Cache) CacheFor(l Lifetime) *Cache {
	n := c.copy()
	n.lifetime = l
	n.avoid = l.IsZero()
	return n
}

// CacheForever caches the result until its tags are flushed (cacheForever()).
func (c *Cache) CacheForever() *Cache { return c.CacheFor(Forever()) }

// DontCache skips the cache (dontCache()). CacheFor turns it back on.
func (c *Cache) DontCache() *Cache { return c.AvoidCache(true) }

// AvoidCache sets whether the cache is avoided (dontCache($avoidCache)).
func (c *Cache) AvoidCache(avoid bool) *Cache {
	n := c.copy()
	n.avoid = avoid
	return n
}

// CachePrefix sets the key prefix (cachePrefix()).
func (c *Cache) CachePrefix(prefix string) *Cache {
	n := c.copy()
	n.prefix = prefix
	return n
}

// CacheTags replaces the tags of the query (cacheTags()).
func (c *Cache) CacheTags(tags ...string) *Cache {
	n := c.copy()
	n.tags = slices.Clone(tags)
	return n
}

// AppendCacheTags adds tags without duplicates (appendCacheTags()).
func (c *Cache) AppendCacheTags(tags ...string) *Cache {
	n := c.copy()
	for _, t := range tags {
		if !slices.Contains(n.tags, t) {
			n.tags = append(n.tags, t)
		}
	}
	return n
}

// CacheBaseTags replaces the base tags, the tags every cached query of a
// model carries (cacheBaseTags()).
func (c *Cache) CacheBaseTags(tags ...string) *Cache {
	n := c.copy()
	n.baseTags = slices.Clone(tags)
	return n
}

// WithPlainKey uses the readable key instead of its hash (withPlainKey()).
func (c *Cache) WithPlainKey(plain bool) *Cache {
	n := c.copy()
	n.plainKey = plain
	return n
}

// ShouldAvoidCache reports whether the query skips the cache
// (shouldAvoidCache()). A query with no lifetime skips it too.
func (c *Cache) ShouldAvoidCache() bool { return c.avoid || c.lifetime.IsZero() }

// ShouldUsePlainKey reports whether keys are plain (shouldUsePlainKey()).
func (c *Cache) ShouldUsePlainKey() bool { return c.plainKey }

// GetCacheFor returns the lifetime (getCacheFor()).
func (c *Cache) GetCacheFor() Lifetime { return c.lifetime }

// GetCacheTags returns the tags of the query (getCacheTags()).
func (c *Cache) GetCacheTags() []string { return slices.Clone(c.tags) }

// GetCacheBaseTags returns the base tags (getCacheBaseTags()).
func (c *Cache) GetCacheBaseTags() []string { return slices.Clone(c.baseTags) }

// GetCachePrefix returns the key prefix (getCachePrefix()).
func (c *Cache) GetCachePrefix() string { return c.prefix }

// EffectiveTags returns the tags entries are stored under: the query's own
// tags and the base tags, sorted, without duplicates.
func (c *Cache) EffectiveTags() []string {
	tags := append(slices.Clone(c.tags), c.baseTags...)
	slices.Sort(tags)
	return slices.Compact(tags)
}

// GetCacheKey returns the key without its tag namespace: the prefix, a colon
// and the hashed or plain key (getCacheKey()).
func (c *Cache) GetCacheKey(k Key) string { return c.prefix + ":" + c.GenerateCacheKey(k) }

// GenerateCacheKey returns the hashed or plain key without the prefix
// (generateCacheKey()).
func (c *Cache) GenerateCacheKey(k Key) string {
	if c.plainKey {
		return k.Plain()
	}
	return k.Hashed()
}

// Remember returns the cached result of key, or else fn's result, which is
// then cached. A query that skips the cache runs fn every time. A cached
// value that cannot be decoded as T counts as missing and is replaced. fn's
// error comes back as it is and nothing is cached.
func Remember[T any](ctx context.Context, c *Cache, key Key, fn func(context.Context) (T, error)) (T, error) {
	var zero T
	if c.ShouldAvoidCache() || c.backend == nil {
		return fn(ctx)
	}
	ttl, store := c.lifetime.resolve(c.now())
	if !store {
		return fn(ctx)
	}

	// The tag ids are read before the query runs. A flush that lands while
	// the query runs replaces an id, so the result is stored under a
	// namespace nobody reads, never under the new one.
	storage, err := c.storageKey(ctx, key)
	if err != nil {
		return zero, err
	}
	if raw, ok, err := c.backend.Get(ctx, storage); err != nil {
		return zero, err
	} else if ok {
		var v T
		if json.Unmarshal([]byte(raw), &v) == nil {
			return v, nil
		}
	}

	v, err := fn(ctx)
	if err != nil {
		return zero, err
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return zero, err
	}
	if err := c.backend.Put(ctx, storage, string(raw), ttl); err != nil {
		return zero, err
	}
	return v, nil
}

// Forget removes the cached result of one key.
func (c *Cache) Forget(ctx context.Context, key Key) (bool, error) {
	storage, err := c.storageKey(ctx, key)
	if err != nil {
		return false, err
	}
	return c.backend.Forget(ctx, storage)
}

// FlushQueryCache flushes the entries that carry tags, or the base tags when
// none are given (flushQueryCache()). It returns the number of tags flushed.
func (c *Cache) FlushQueryCache(ctx context.Context, tags ...string) (int, error) {
	if len(tags) == 0 {
		tags = c.baseTags
	}
	for _, t := range tags {
		if err := c.FlushQueryCacheWithTag(ctx, t); err != nil {
			return 0, err
		}
	}
	return len(tags), nil
}

// FlushQueryCacheWithTag flushes the entries that carry one tag
// (flushQueryCacheWithTag()).
func (c *Cache) FlushQueryCacheWithTag(ctx context.Context, tag string) error {
	id, err := newID()
	if err != nil {
		return err
	}
	return c.backend.Put(ctx, tagKey(tag), id, 0)
}

func (c *Cache) storageKey(ctx context.Context, k Key) (string, error) {
	key := c.GetCacheKey(k)
	tags := c.EffectiveTags()
	if len(tags) == 0 {
		return key, nil
	}
	ids := make([]string, 0, len(tags))
	for _, t := range tags {
		id, err := c.tagID(ctx, t)
		if err != nil {
			return "", err
		}
		ids = append(ids, id)
	}
	sum := sha256.Sum256([]byte(strings.Join(ids, "|")))
	return hex.EncodeToString(sum[:]) + ":" + key, nil
}

func (c *Cache) tagID(ctx context.Context, tag string) (string, error) {
	key := tagKey(tag)
	if id, ok, err := c.backend.Get(ctx, key); err != nil {
		return "", err
	} else if ok {
		return id, nil
	}
	id, err := newID()
	if err != nil {
		return "", err
	}
	if err := c.backend.Put(ctx, key, id, 0); err != nil {
		return "", err
	}
	return id, nil
}

func tagKey(tag string) string { return "tag:" + tag + ":key" }

func newID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}
