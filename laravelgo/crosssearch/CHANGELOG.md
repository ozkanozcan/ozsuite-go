# Changelog

## v0.1.0

- Laravel Go package: reads the `CROSS_SEARCH_*` environment variables, registers the `Service` and `From(ctx)`. It
  works without being installed, with the defaults.
- `Search` over `model.Builder` queries: `Add`, `AddFullText`, `AddMany` (`Of`, `FullTextOf`), `OrderBy`,
  `OrderByAsc`, `OrderByDesc`, `OrderByRelevance`, `OrderByModel`, `ExactMatch`, `SoundsLike`, `IgnoreCase`,
  `BeginWithWildcard`, `EndWithWildcard`, `EscapeLike`, `DontParseTerm`, `ParseTerms`, `On`, `Clone`.
- `Search`, `Paginate`, `SimplePaginate`, `Count`, `CountBySource` and `ToSQL`, run through the framework's query
  builder; models are loaded with one query per model type, keeping the builder's scopes.
- Columns of relations (`comments.body`, nested) use the framework's relation filters.
- `Result` with `As` and `Models`, `TypeName` (`SearchType()` method or the Go type name).
- Core types, errors and helpers re-exported from `github.com/ozkanozcan/ozsuite-go/crosssearch`.
