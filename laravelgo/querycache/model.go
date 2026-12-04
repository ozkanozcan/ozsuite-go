package querycache

import (
	"context"
	"fmt"
	"reflect"

	core "github.com/ozkanozcan/ozsuite-go/querycache"
)

// Settings are what a model tells the query cache: the counterpart of the
// properties of the QueryCacheable trait of the PHP package ($cacheFor,
// $cacheTags, $cachePrefix, $cacheDriver, $cacheUsePlainKey) and of its
// *Value() methods. Zero fields mean "not set".
type Settings struct {
	// For is how long queries of the model are cached by [Query.Cached].
	// Zero falls back to QUERY_CACHE_TTL.
	For core.Lifetime
	// Tags are added to every query of the model.
	Tags []string
	// BaseTags replace the tags every query of the model carries, the
	// model's name by default (getCacheBaseTags()).
	BaseTags []string
	// Prefix is the key prefix of the model's queries.
	Prefix string
	// Store is the cache store of the model's queries.
	Store string
	// PlainKey uses readable keys for the model's queries.
	PlainKey bool
}

// Cacheable is optionally implemented by models (on the value or the pointer)
// with their own cache settings:
//
//	func (Post) QueryCache() querycache.Settings {
//		return querycache.Settings{For: querycache.Minutes(10), Tags: []string{"posts"}}
//	}
type Cacheable interface {
	// QueryCache returns the settings of the model.
	QueryCache() Settings
}

// Invalidator is optionally implemented by models that flush other tags than
// their base tags when a row is written: getCacheTagsToInvalidateOnUpdate().
// relation is empty for the model's own writes. Laravel Go does not report
// pivot changes, so it is always empty today.
type Invalidator interface {
	// CacheTagsToInvalidateOnUpdate returns the tags to flush.
	CacheTagsToInvalidateOnUpdate(relation string) []string
}

// modelName is the base tag of M: the name of the type.
func modelName[M any]() string { return reflect.TypeFor[M]().Name() }

func settingsOf[M any]() Settings {
	if c, ok := any(new(M)).(Cacheable); ok {
		return c.QueryCache()
	}
	return Settings{}
}

func baseTags[M any]() []string {
	if s := settingsOf[M](); len(s.BaseTags) > 0 {
		return s.BaseTags
	}
	return []string{modelName[M]()}
}

// FlushModel flushes the cache of a model value after it was written: the
// tags of [Invalidator], or the model's base tags. It is what [Observe] runs,
// exposed for writes that dispatch no model events (query updates, deletes,
// inserts and upserts).
//
// It returns an error when the model names no tag to flush (the PHP package
// throws too) or when the cache store cannot be written.
func FlushModel[M any](ctx context.Context, m M) (int, error) {
	var tags []string
	if inv, ok := any(&m).(Invalidator); ok {
		tags = inv.CacheTagsToInvalidateOnUpdate("")
	} else {
		tags = baseTags[M]()
	}
	if len(tags) == 0 {
		return 0, fmt.Errorf("querycache: automatic invalidation for %s works only if at least one tag to be invalidated is specified", modelName[M]())
	}
	return flushIn(ctx, settingsOf[M]().Store, tags)
}

// Flush flushes the entries that carry any of tags in the configured cache
// store (Model::flushQueryCache($tags)).
func Flush(ctx context.Context, tags ...string) (int, error) {
	return flushIn(ctx, "", tags)
}

// FlushTag flushes the entries that carry one tag
// (Model::flushQueryCacheWithTag($tag)).
func FlushTag(ctx context.Context, tag string) error {
	_, err := flushIn(ctx, "", []string{tag})
	return err
}

func flushIn(ctx context.Context, store string, tags []string) (int, error) {
	b, err := repository(ctx, store)
	if err != nil {
		return 0, err
	}
	return core.New(b).FlushQueryCache(ctx, tags...)
}
