# Changelog

## v0.1.0

- Package: settings from the environment, the migration (`abilities`, `roles`, `assigned_roles`, `permissions`, names
  configurable), the bouncer as a service (`From(ctx)`), framework cache adapter.
- `SQLStore` over go.laravel.com/db (SQLite, PostgreSQL, MySQL through the framework drivers).
- `bouncer:clean` command (`--unassigned`, `--orphaned`).
- Middleware: `CanAbility`, `RequiresRole`, `ScopeBouncer`; `ForRequest`.
