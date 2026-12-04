# Changelog

## v0.1.0

- `Filterable` models (`ModelFilter()` method), `Of`, `Using`, `ApplyTo` and `Filtered` with `Get`, `First`, `Scope`,
  `PaginateFilter` and `SimplePaginateFilter` (the page links keep the filters).
- Relation filters: `WhereHas` and `Related` with `RelationSpec` (input aliases, related filter, setup, local
  constraints), on top of the framework's `WhereHas`, including dotted relation paths.
- `WhereLike`, `WhereBeginsWith`, `WhereEndsWith`.
- Package `New()` reading `PAGINATION_LIMIT_DEFAULT`, `ELOQUENTFILTER_PATH`, `ELOQUENTFILTER_MODEL_IMPORT`,
  `ELOQUENTFILTER_STUB`; `From` and `ConfigFrom` (defaults without the package).
- The `model:filter` command with `--force`, a default stub, custom stubs and nested names.
- Core types re-exported from `github.com/ozkanozcan/ozsuite-go/modelfilter`.
