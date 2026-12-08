# laravelgo/querycache

> Part of **OzSuite**, open-source packages for Laravel Rust by Özkan Özcan. A community package, not an official Laravel package. See [all OzSuite packages](https://github.com/ozkanozcan/laravel-rust-packages).

Cache the results of [Laravel Go](https://laravel.com/go) model queries in the framework cache: `CacheFor`,
`CacheForever`, tags, prefixes, a cache store of your choice, `Flush`, automatic flushing when a model is written,
and `DontCache`. A thin adapter over the framework-independent [querycache](../../querycache) core module.

**Laravel Go counterpart of [rennokki/laravel-eloquent-query-cache](https://github.com/renoki-co/laravel-eloquent-query-cache)**
(created by Alex Renoki and Renoki Co., Apache-2.0).

A community package, not an official Laravel package. Laravel Go is pre-1.0, so its API may change; all framework code
lives in this module, the core does not depend on it. The Rust counterpart is the crate `laravel-query-cache`.

## Install

```shell
go get github.com/ozkanozcan/ozsuite-go/laravelgo/querycache
```

Requires Go 1.27 and Laravel Go v0.3.0. Installing the package is optional: it reads the `QUERY_CACHE_*` defaults,
adds the `query-cache:flush` command and registers the models whose cache flushes on writes. List it in
`bootstrap/app.go`:

```go
Packages: []laravel.Package{
	querycache.New(
		querycache.Observe[Post](), // flush Post's cache when a Post is created, updated or deleted
		querycache.Configure(func(c *querycache.Config) { c.Prefix = "app" }),
	),
},
```

Without the package, cached queries still work with the defaults of `DefaultConfig()` and nothing flushes by itself.

## Configuration

The PHP package has no config file. These variables are additions for Laravel Go (see [.env.example](.env.example)).

| Variable | Default | Meaning |
| --- | --- | --- |
| `QUERY_CACHE_ENABLED` | `true` | Turn query caching off everywhere. |
| `QUERY_CACHE_STORE` | default store | The cache store results go to, by name. |
| `QUERY_CACHE_PREFIX` | `leqc` | The prefix of every cache key. |
| `QUERY_CACHE_TTL` | unset | Seconds that `Cached()` uses when a model sets no lifetime. |
| `QUERY_CACHE_PLAIN_KEY` | `false` | Readable keys instead of hashed ones. |

## Usage

```go
posts, err := querycache.From(model.Query[Post]().WhereEq("published", true)).
	CacheFor(querycache.Minutes(10)).
	CacheTags("homepage").  // CacheTags / AppendCacheTags
	CachePrefix("app").
	CacheDriver("redis").   // a cache store by name
	WithPlainKey(true).
	Get(ctx)

total, err := querycache.From(model.Query[Post]()).CacheForever().Count(ctx)
live, err := querycache.From(model.Query[Post]()).CacheFor(querycache.Seconds(60)).DontCache().Get(ctx)
```

Cached reads: `Get`, `First`, `Find`, `FindMany`, `Paginate`, `SimplePaginate`, `Count`, `Exists`, `Sum`, `Avg`, `Min`,
`Max`, `Pluck`, `Value`. A missing row returns `*db.NotFoundError` like the framework, and the miss is cached too.
Results are stored as JSON, so fields tagged `json:"-"` are not kept.

Every query of a model carries the model's type name as its base tag. Flush by tag:

```go
querycache.Flush(ctx, "homepage", "Post") // Model::flushQueryCache([...])
querycache.FlushTag(ctx, "homepage")      // Model::flushQueryCacheWithTag('homepage')
```

```shell
go run . query-cache:flush Post homepage --store=redis
```

### Model settings and automatic flushing

```go
func (Post) QueryCache() querycache.Settings {
	return querycache.Settings{For: querycache.Minutes(10), Tags: []string{"posts"}}
}

posts, err := querycache.From(model.Query[Post]()).Cached().Get(ctx) // lifetime, tags, prefix, store, key style
```

`Observe[Post]()` is `static $flushCacheOnUpdate = true`: the framework's `Created`, `Updated` and `Deleted` events flush
the model's base tags, or the tags of the optional `Invalidator` interface
(`CacheTagsToInvalidateOnUpdate(relation string) []string`). As in PHP, a model that returns no tag fails the write with
a clear error. Writes through a query (`Delete`, `InsertMany`, `Upsert`) dispatch no model events: call
`querycache.FlushModel(ctx, post)` or `querycache.Flush` after them.

## Differences from the PHP package

- Tags work on every store (the framework cache has none, so they are emulated with namespace ids), so flushing never
  reports failure for lack of tag support.
- A zero lifetime caches nothing; PHP keeps it forever. "Forever" is ten years on the framework's stores.
- Keys are not compatible with the PHP package's and values are JSON: do not share a store with a PHP application.
- Settings are an optional `QueryCache()` method instead of properties.
- The database connection name is part of the key only when you set it with `Connection`.
- Pivot events and `useWritePdo()` have no counterpart: Laravel Go reports no pivot events, and queries that must not be
  cached call `DontCache()`.

## Coverage of the PHP package

| Feature of `rennokki/laravel-eloquent-query-cache` | Status |
| --- | --- |
| `cacheFor()` with seconds or a `DateTime` | done (`CacheFor`, `Seconds`, `Until`) |
| `cacheFor(null)`, `dontCache()`, `doNotCache()` | done (`DontCache`) |
| `cacheForever()` | done |
| `cachePrefix()` | done |
| `cacheTags()`, `appendCacheTags()`, `cacheBaseTags()` | done |
| `cacheDriver()` | done (`CacheDriver`, a store name) |
| `withPlainKey()`, hashed keys | done (SHA-256) |
| `flushQueryCache()`, `flushQueryCacheWithTag()` | done (`Flush`, `FlushTag`) |
| `getCacheKey()` and the getters | done |
| `QueryCacheable` model settings and `*Value()` methods | done (`Cacheable`) |
| `getCacheBaseTags()`, `getCacheTagsToInvalidateOnUpdate()` | done (`Settings.BaseTags`, `Invalidator`) |
| `$flushCacheOnUpdate` and the observer for created, updated, deleted | done (`Observe`) |
| Cached `get`, `first`, `find`, `pluck`, `value`, `count`, `sum`, `min`, `max`, `avg`, `exists`, `paginate`, `simplePaginate` | done |
| Config, package registration, console command | added (`QUERY_CACHE_*`, `New`, `query-cache:flush`) |
| Query builder (`DB::table`) caching | not done: only model queries are wrapped |
| `selectSub()` merging the subquery's tags | not done: add them with `AppendCacheTags` |
| Observer for `forceDeleted`, `restored`, pivot attach/detach/update | not applicable: Laravel Go has no such events |
| `useWritePdo()` disables the cache | not applicable |
| Livewire support, `QueryCacheModuleInterface` | not applicable in Go |

**Estimated coverage: about 80% of the PHP package's features, including its Laravel integration.**

## Testing

```shell
go test ./...
```

The tests run against the framework's in-memory SQLite and memory cache. No external service is used.

## License

MIT. See [LICENSE](LICENSE). The API mirrors `rennokki/laravel-eloquent-query-cache` (Apache-2.0, Copyright Renoki
Co.); its notice is in [NOTICE](NOTICE) and the license text in [LICENSE-APACHE](LICENSE-APACHE).
