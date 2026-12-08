# querycache

> Part of **OzSuite**, open-source packages for Laravel Rust by Özkan Özcan. A community package, not an official Laravel package. See [all OzSuite packages](https://github.com/ozkanozcan/laravel-rust-packages).

Framework-independent query result caching: the core of the Go counterpart of
[rennokki/laravel-eloquent-query-cache](https://github.com/renoki-co/laravel-eloquent-query-cache) (created by Alex
Renoki and Renoki Co., Apache-2.0). It builds cache keys, emulates cache tags on any store and remembers results in
any `Backend`. The Laravel Go adapter is [laravelgo/querycache](../laravelgo/querycache).

A community package, not an official Laravel package.

**Laravel Go compatibility:** the adapter module [laravelgo/querycache](../laravelgo/querycache) requires Laravel Go v0.3.0
since v0.1.1.

## Install

```shell
go get github.com/ozkanozcan/ozsuite-go/querycache
```

## Use

```go
c := querycache.New(querycache.NewMemoryBackend()).
	CacheFor(querycache.Minutes(10)).
	CacheBaseTags("posts")

key := querycache.Key{Connection: "app", Method: "get", SQL: "select * from posts"}
posts, err := querycache.Remember(ctx, c, key, loadPosts) // the second call reads the cache

_, err = c.FlushQueryCache(ctx) // no tags given: the base tags
```

A `Cache` is immutable: every option method returns a copy. A new `Cache` caches nothing until `CacheFor` or
`CacheForever` is called, like the PHP builder. Results are stored as JSON.

| Method | PHP |
| --- | --- |
| `CacheFor(Seconds(60))`, `Minutes`, `Hours`, `Days`, `For(d)`, `Until(t)` | `cacheFor()` |
| `CacheForever()` | `cacheForever()` |
| `DontCache()`, `AvoidCache(bool)` | `dontCache()`, `doNotCache()` |
| `CachePrefix`, `CacheTags`, `AppendCacheTags`, `CacheBaseTags`, `WithPlainKey` | the same names |
| `FlushQueryCache(ctx, tags...)`, `FlushQueryCacheWithTag` | `flushQueryCache()`, `flushQueryCacheWithTag()` |
| `GetCacheKey`, `GenerateCacheKey`, `Key.Plain`, `Key.Hashed` | `getCacheKey()`, `generateCacheKey()`, `generatePlainCacheKey()` |

## Differences from the PHP package

- Tags work on every backend: each tag has a random id in the store, an entry lives under a hash of its tags' ids, and
  flushing a tag replaces its id. Flushed entries are orphaned and go away with their lifetime.
- A zero duration caches nothing; PHP keeps it forever.
- Keys hash length-prefixed parts, so two queries cannot collide by concatenation. The hashes are equal to the Rust
  crate's, but values are JSON, so PHP applications must not share a store with Go or Rust ones.

## Coverage of the PHP package

The core covers the query-builder side of the package: cacheFor (seconds or a moment), cacheForever, dontCache,
cachePrefix, cacheTags, appendCacheTags, cacheBaseTags, withPlainKey, the flush methods, key generation and the
getters. The model side (QueryCacheable settings, flushing on model events, cacheDriver, pagination and aggregates,
config, command) lives in the adapter, which documents the full table. Estimated coverage of the pair: about 85%.

## Testing

```shell
go test ./...
```

Pure unit tests, no external service.

## Support and custom work

This package is built and maintained by [Özkan Özcan](https://ozkanozcan.com). See it running in the
[live demo](https://godemo.ozkanozcan.com).

Need a fix sooner, a custom feature, a port of another Laravel package, or a project moved to Laravel Go?
[Hire me](https://ozkanozcan.com/laravel-rust/?utm_source=github&utm_medium=readme&utm_campaign=ozsuite-go-querycache): I reply within one working day.

## License

MIT. See [LICENSE](LICENSE). The API mirrors `rennokki/laravel-eloquent-query-cache` (Apache-2.0, Copyright Renoki
Co.); its notice is in [NOTICE](NOTICE) and the license text in [LICENSE-APACHE](LICENSE-APACHE).
