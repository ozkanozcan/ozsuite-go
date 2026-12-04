# Changelog

## v0.1.0

- `Cache`: `CacheFor`, `CacheForever`, `DontCache`, `AvoidCache`, `CachePrefix`, `CacheTags`, `AppendCacheTags`,
  `CacheBaseTags`, `WithPlainKey`, the getters, `FlushQueryCache`, `FlushQueryCacheWithTag`, `Forget` and the generic
  `Remember`.
- `Key` with SHA-256 (length-prefixed) and plain forms. The hashes equal the Rust crate laravel-query-cache's.
- `Lifetime`: seconds, a duration, a moment, or forever.
- Tags on every `Backend`, emulated with namespace ids the way Laravel's tagged cache works.
- `Backend` interface and a `MemoryBackend`.
