package querycache

import (
	"context"
	"fmt"
	"reflect"
	"strings"

	core "github.com/ozkanozcan/ozsuite-go/querycache"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/pagination"
)

// Query is a model query whose results go through the cache: the counterpart
// of the Rennokki\QueryCache\Query\Builder. Start with [From], chain the
// options, then run the query with the methods below. Results are stored as
// JSON, so fields tagged json:"-" are not kept in the cache.
//
// A Query is immutable: every option method returns a copy.
//
//	posts, err := querycache.From(model.Query[Post]().Latest("id")).
//		CacheFor(querycache.Minutes(10)).
//		CacheTags("homepage").
//		Get(ctx)
//
// What the PHP package has as cacheDriver() is [Query.CacheDriver]: the name
// of a cache store.
type Query[M any] struct {
	builder    *model.Builder[M]
	options    []func(*core.Cache) *core.Cache
	store      string
	connection string
	modelBase  bool
}

// From wraps a model query. It does not cache until [Query.CacheFor],
// [Query.CacheForever] or [Query.Cached] is called. Every query of M carries
// the name of M as its base tag, so [Observe] and [FlushModel] flush it.
func From[M any](builder *model.Builder[M]) *Query[M] {
	return (&Query[M]{builder: builder}).with(func(c *core.Cache) *core.Cache {
		return c.CacheBaseTags(baseTags[M]()...)
	})
}

func (q *Query[M]) with(option func(*core.Cache) *core.Cache) *Query[M] {
	n := *q
	n.options = append(append([]func(*core.Cache) *core.Cache(nil), q.options...), option)
	return &n
}

// CacheFor caches the result for l (cacheFor()).
func (q *Query[M]) CacheFor(l Lifetime) *Query[M] {
	return q.with(func(c *core.Cache) *core.Cache { return c.CacheFor(l) })
}

// CacheForever caches the result until its tags are flushed (cacheForever()).
func (q *Query[M]) CacheForever() *Query[M] { return q.CacheFor(core.Forever()) }

// DontCache skips the cache (dontCache()). CacheFor turns it back on.
func (q *Query[M]) DontCache() *Query[M] {
	return q.with(func(c *core.Cache) *core.Cache { return c.DontCache() })
}

// CachePrefix sets the key prefix (cachePrefix()).
func (q *Query[M]) CachePrefix(prefix string) *Query[M] {
	return q.with(func(c *core.Cache) *core.Cache { return c.CachePrefix(prefix) })
}

// CacheTags replaces the tags of the query (cacheTags()).
func (q *Query[M]) CacheTags(tags ...string) *Query[M] {
	return q.with(func(c *core.Cache) *core.Cache { return c.CacheTags(tags...) })
}

// AppendCacheTags adds tags to the query's (appendCacheTags()).
func (q *Query[M]) AppendCacheTags(tags ...string) *Query[M] {
	return q.with(func(c *core.Cache) *core.Cache { return c.AppendCacheTags(tags...) })
}

// CacheBaseTags replaces the base tags, the ones every cached query of a
// model carries (cacheBaseTags()).
func (q *Query[M]) CacheBaseTags(tags ...string) *Query[M] {
	return q.with(func(c *core.Cache) *core.Cache { return c.CacheBaseTags(tags...) })
}

// WithPlainKey uses readable keys instead of hashed ones (withPlainKey()).
func (q *Query[M]) WithPlainKey(plain bool) *Query[M] {
	return q.with(func(c *core.Cache) *core.Cache { return c.WithPlainKey(plain) })
}

// CacheDriver uses the named cache store for this query (cacheDriver()).
func (q *Query[M]) CacheDriver(store string) *Query[M] {
	n := *q
	n.store = store
	return &n
}

// Connection sets the database connection name that is part of the cache key.
// It does not change the connection the query runs on: use the builder's On for
// that.
func (q *Query[M]) Connection(name string) *Query[M] {
	n := *q
	n.connection = name
	return &n
}

// Cached caches with the model's own settings: the lifetime, tags, prefix,
// store and key style of its [Cacheable] implementation. Without a lifetime
// there or in QUERY_CACHE_TTL the query is not cached. Call it before the
// option methods that should win over the model.
func (q *Query[M]) Cached() *Query[M] {
	s := settingsOf[M]()
	n := q
	if len(s.BaseTags) > 0 {
		n = n.CacheBaseTags(s.BaseTags...)
	}
	if len(s.Tags) > 0 {
		n = n.CacheTags(s.Tags...)
	}
	if s.Prefix != "" {
		n = n.CachePrefix(s.Prefix)
	}
	if s.Store != "" {
		n = n.CacheDriver(s.Store)
	}
	if s.PlainKey {
		n = n.WithPlainKey(true)
	}
	if !s.For.IsZero() {
		return n.CacheFor(s.For)
	}
	return n.defaultTTL()
}

// defaultTTL marks the query to take QUERY_CACHE_TTL when it runs and has no
// lifetime of its own.
func (q *Query[M]) defaultTTL() *Query[M] {
	n := *q
	n.modelBase = true
	return &n
}

// Options returns the caching options the query has when it runs against
// ctx's application, for inspection (getCacheFor(), getCacheTags() ...).
func (q *Query[M]) Options(ctx context.Context) (*core.Cache, error) {
	b, err := repository(ctx, q.store)
	if err != nil {
		return nil, err
	}
	return q.cache(ctx, b), nil
}

func (q *Query[M]) cache(ctx context.Context, b Backend) *core.Cache {
	cfg := configFrom(ctx)
	c := core.New(b).CachePrefix(cfg.Prefix).WithPlainKey(cfg.PlainKey)
	for _, option := range q.options {
		c = option(c)
	}
	if q.modelBase && c.GetCacheFor().IsZero() && cfg.TTL > 0 {
		c = c.CacheFor(core.For(cfg.TTL))
	}
	if !cfg.Enabled {
		c = c.DontCache()
	}
	return c
}

// ShouldAvoidCache reports whether the query skips the cache
// (shouldAvoidCache()): it has no lifetime, it was told not to cache, or
// QUERY_CACHE_ENABLED is off.
func (q *Query[M]) ShouldAvoidCache(ctx context.Context) bool {
	return q.cache(ctx, nil).ShouldAvoidCache()
}

// CacheKey returns the cache key of the query read with method (getCacheKey()),
// for debugging and [Query.Forget].
func (q *Query[M]) CacheKey(ctx context.Context, method string) (string, error) {
	key, err := q.key(ctx, method, q.builder)
	if err != nil {
		return "", err
	}
	return q.cache(ctx, nil).GetCacheKey(key), nil
}

// Forget removes the cached result of the query read with method (get, first,
// count ...).
func (q *Query[M]) Forget(ctx context.Context, method string) (bool, error) {
	key, err := q.key(ctx, method, q.builder)
	if err != nil {
		return false, err
	}
	b, err := repository(ctx, q.store)
	if err != nil {
		return false, err
	}
	return q.cache(ctx, b).Forget(ctx, key)
}

// FlushQueryCache flushes the entries that carry this query's tags and base
// tags. It returns the number of tags flushed.
func (q *Query[M]) FlushQueryCache(ctx context.Context) (int, error) {
	b, err := repository(ctx, q.store)
	if err != nil {
		return 0, err
	}
	c := q.cache(ctx, b)
	return c.FlushQueryCache(ctx, c.EffectiveTags()...)
}

func (q *Query[M]) key(ctx context.Context, method string, keyed *model.Builder[M]) (core.Key, error) {
	sql, args, err := keyed.ToSQL(ctx)
	if err != nil {
		return core.Key{}, err
	}
	bindings := make([]string, len(args))
	for i, a := range args {
		bindings[i] = fmt.Sprintf("%T:%v", a, a)
	}
	return core.Key{Connection: q.connection, Method: method, SQL: sql, Bindings: bindings}, nil
}

// through runs fn through the cache, keyed by keyed read with method.
func through[M, T any](ctx context.Context, q *Query[M], method string, keyed *model.Builder[M], fn func(context.Context) (T, error)) (T, error) {
	b, err := repository(ctx, q.store)
	if err != nil {
		var zero T
		return zero, err
	}
	c := q.cache(ctx, b)
	if c.ShouldAvoidCache() {
		return fn(ctx)
	}
	key, err := q.key(ctx, method, keyed)
	if err != nil {
		var zero T
		return zero, err
	}
	return core.Remember(ctx, c, key, fn)
}

// Get returns every matching model, cached.
func (q *Query[M]) Get(ctx context.Context) ([]M, error) {
	return through(ctx, q, "get", q.builder, q.builder.Get)
}

// found is a cached First or Find, which keeps a miss.
type found[M any] struct {
	Row *M `json:"row"`
}

func first[M any](ctx context.Context, q *Query[M], keyed *model.Builder[M], fn func(context.Context) (M, error)) (M, error) {
	var zero M
	hit, err := through(ctx, q, "first", keyed, func(ctx context.Context) (found[M], error) {
		row, err := fn(ctx)
		if db.IsNotFound(err) {
			return found[M]{}, nil
		}
		if err != nil {
			return found[M]{}, err
		}
		return found[M]{Row: &row}, nil
	})
	if err != nil {
		return zero, err
	}
	if hit.Row == nil {
		return zero, &db.NotFoundError{}
	}
	return *hit.Row, nil
}

// First returns the first matching model, cached. A missing row returns
// *db.NotFoundError like the framework's First, and the miss is cached too.
func (q *Query[M]) First(ctx context.Context) (M, error) {
	return first(ctx, q, q.builder.Limit(1), q.builder.First)
}

// Find returns the model whose primary key equals key, cached. A missing row
// returns *db.NotFoundError, and the miss is cached too.
func (q *Query[M]) Find(ctx context.Context, key any) (M, error) {
	return first(ctx, q, q.builder.Limit(1).WhereEq(keyColumn[M](), key), func(ctx context.Context) (M, error) {
		return q.builder.Find(ctx, key)
	})
}

// FindMany returns the models whose primary keys match keys, cached.
func (q *Query[M]) FindMany(ctx context.Context, keys any) ([]M, error) {
	return through(ctx, q, "get", q.builder.WhereIn(keyColumn[M](), keys), func(ctx context.Context) ([]M, error) {
		return q.builder.FindMany(ctx, keys)
	})
}

// Count returns the number of matching models, cached.
func (q *Query[M]) Count(ctx context.Context) (int, error) {
	return through(ctx, q, "count", q.builder, q.builder.Count)
}

// Exists reports whether any model matches, cached.
func (q *Query[M]) Exists(ctx context.Context) (bool, error) {
	return through(ctx, q, "exists", q.builder, q.builder.Exists)
}

// Sum returns the sum of a column, cached.
func (q *Query[M]) Sum[V any](ctx context.Context, column string) (V, error) {
	return through(ctx, q, "sum:"+column, q.builder, func(ctx context.Context) (V, error) {
		return q.builder.Sum[V](ctx, column)
	})
}

// Avg returns the average of a column, cached.
func (q *Query[M]) Avg[V any](ctx context.Context, column string) (V, error) {
	return through(ctx, q, "avg:"+column, q.builder, func(ctx context.Context) (V, error) {
		return q.builder.Avg[V](ctx, column)
	})
}

// Min returns the smallest value of a column, cached.
func (q *Query[M]) Min[V any](ctx context.Context, column string) (V, error) {
	return through(ctx, q, "min:"+column, q.builder, func(ctx context.Context) (V, error) {
		return q.builder.Min[V](ctx, column)
	})
}

// Max returns the largest value of a column, cached.
func (q *Query[M]) Max[V any](ctx context.Context, column string) (V, error) {
	return through(ctx, q, "max:"+column, q.builder, func(ctx context.Context) (V, error) {
		return q.builder.Max[V](ctx, column)
	})
}

// Pluck returns one column of every matching model, cached.
func (q *Query[M]) Pluck[V any](ctx context.Context, column string) ([]V, error) {
	return through(ctx, q, "pluck:"+column, q.builder, func(ctx context.Context) ([]V, error) {
		return q.builder.Pluck[V](ctx, column)
	})
}

// Value returns one column of the first matching model, cached. A missing
// row returns *db.NotFoundError.
func (q *Query[M]) Value[V any](ctx context.Context, column string) (V, error) {
	return through(ctx, q, "value:"+column, q.builder.Limit(1), func(ctx context.Context) (V, error) {
		return q.builder.Value[V](ctx, column)
	})
}

// pageOf is a cached page: the models and the total, kept together so a flush
// forgets both.
type pageOf[M any] struct {
	Items []M `json:"items"`
	Total int `json:"total"`
}

// Paginate returns the requested page and the total count, cached together.
func (q *Query[M]) Paginate(ctx context.Context, page pagination.Page) (*pagination.Paginator[M], error) {
	size := max(page.Size, 1)
	method := fmt.Sprintf("paginate:%d:%d", max(page.Number, 1), size)
	cached, err := through(ctx, q, method, q.builder, func(ctx context.Context) (pageOf[M], error) {
		total, err := q.builder.Count(ctx)
		if err != nil {
			return pageOf[M]{}, err
		}
		items := []M{}
		if page.Offset() < total {
			items, err = q.builder.Offset(page.Offset()).Limit(size).Get(ctx)
			if err != nil {
				return pageOf[M]{}, err
			}
		}
		return pageOf[M]{Items: items, Total: total}, nil
	})
	if err != nil {
		return nil, err
	}
	return pagination.New(cached.Items, cached.Total, page), nil
}

// SimplePaginate returns the requested page without a count, cached.
func (q *Query[M]) SimplePaginate(ctx context.Context, page pagination.Page) (*pagination.SimplePaginator[M], error) {
	size := max(page.Size, 1)
	method := fmt.Sprintf("simple:%d:%d", max(page.Number, 1), size)
	items, err := through(ctx, q, method, q.builder, func(ctx context.Context) ([]M, error) {
		return q.builder.Offset(page.Offset()).Limit(size + 1).Get(ctx)
	})
	if err != nil {
		return nil, err
	}
	return pagination.NewSimple(items, page), nil
}

// keyColumn returns the primary key column of M.
func keyColumn[M any]() string {
	field, err := model.KeyField(reflect.TypeFor[M]())
	if err != nil {
		return "id"
	}
	column := strings.ToLower(field.Name)
	if name, _, _ := strings.Cut(field.Tag.Get("db"), ","); name != "" && name != "-" {
		column = name
	}
	return column
}
