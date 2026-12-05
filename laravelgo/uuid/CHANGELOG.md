# Changelog

## v0.1.0 - 2026-12-05

- Laravel Go package: reads the `UUID_VERSION` and `UUID_NODE` environment variables, registers the `Service` and
  `From(ctx)`.
- Model integration through the framework's `Creating` hook: `Creating`, `Uuidable`, `Field` and the constructors `Text`,
  `Value`, `Binary`, `SqlServer`, `Bytes` and `Array`, with `WithVersion` and `WithGenerator`. The helpers `UuidVersion`,
  `UsesOrderedUuids`, `UuidTimestamp`, `UuidAsString` and `SetUuidFromString`.
- `Valid` validation rule with version and nil UUID restrictions.
- `BinaryColumn`, `BinaryPrimary` and `BinaryForeign` Blueprint helpers.
- Core types, constants, errors and helpers re-exported from `github.com/ozkanozcan/ozsuite-go/uuid`.
