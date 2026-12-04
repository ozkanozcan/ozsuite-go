# Changelog

## v0.1.0

- Laravel Go package: reads the `QUERY_CACHE_*` environment variables, registers the `Service` and `ServiceOf(ctx)`.
- `From(builder)` wraps a model query: `CacheFor`, `CacheForever`, `DontCache`, `CachePrefix`, `CacheTags`,
  `AppendCacheTags`, `CacheBaseTags`, `CacheDriver`, `WithPlainKey`, `Connection`, `Cached`.
- Cached reads: `Get`, `First`, `Find`, `FindMany`, `Paginate`, `SimplePaginate`, `Count`, `Exists`, `Sum`, `Avg`, `Min`,
  `Max`, `Pluck`, `Value`, plus `Forget`, `CacheKey` and `FlushQueryCache`.
- `Observe[M]()` flushes a model's cache after the framework's `Created`, `Updated` and `Deleted` events; `FlushModel`,
  `Flush` and `FlushTag` flush by hand.
- Optional model interfaces `Cacheable` and `Invalidator`.
- The `query-cache:flush` command.
- Core types re-exported from `github.com/ozkanozcan/ozsuite-go/querycache`.
