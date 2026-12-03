# Changelog

## v0.1.0

- `migrate:generate` command for Laravel Go with the options of `kitloong/laravel-migrations-generator`: `[TABLES]`,
  `--connection`, `--tables`, `--ignore`, `--path`, `--template-path`, `--date`, `--table-filename`,
  `--view-filename`, `--proc-filename`, `--fk-filename`, `--log-with-batch`, `--default-index-names`,
  `--default-fk-names`, `--use-db-collation`, `--skip-log`, `--skip-views`, `--skip-proc`, `--skip-foreign-keys`,
  `--squash` and `--with-has-table`, and the interactive questions about recording the migrations.
- Migrations are written as Laravel Go functions and added to the `All` list in `migrations.go`.
- `Config` read from `MIGRATION_GENERATOR_*` environment variables, `New`, `Register`, `From`.
- `ConnectionDatabase` (the core `Database` for a framework connection), `Introspect` and `Generate`.
- Tests run the whole command on the framework's in-memory SQLite, compare the output with a snapshot, run the
  snapshot as the application's migrations on a fresh database and check that generating again gives the same
  files. MySQL and PostgreSQL output is compiled against the framework and run on a recording connection.
