# Changelog

## v0.1.0 - Initial release

- Laravel Go package: reads the `SLUG_*` environment variables, registers the `Service` and `From(ctx)`.
- Model integration through the framework's `Creating` and `Updating` hooks: `Creating`, `Updating`,
  `Sluggable`, `Source`, `Scope`, and the optional `ColumnNamer`, `Scoper`, `SoftDeleter`, `Configurer`.
- `Generate` for previews and writes that run no hooks, `FindBySlug` for lookups.
- `Format` validation rule.
- Core types, errors and helpers re-exported from `github.com/ozkanozcan/ozsuite-go/slug`.
