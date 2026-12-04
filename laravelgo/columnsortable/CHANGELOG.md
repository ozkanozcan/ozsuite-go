# Changelog

## v0.1.0

- Laravel Go package: reads the `COLUMNSORTABLE_*` settings, registers a service (`From(ctx)`) and a web middleware.
- `Sorter[T]`: the `sortable()` scope for `model.Builder[T]` (`Apply`, `ApplyState`, `ApplyPlan`) with relation joins,
  aliases, hooks (`HookFunc`) and default sorts.
- Template functions `sortablelink`, `sortableurl`, `sortableQuery` and `sortableAttrs`.
- `QueryAppends` for a paginator's query string.
