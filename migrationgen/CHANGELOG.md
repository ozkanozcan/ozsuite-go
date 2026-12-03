# Changelog

## v0.1.0

- `Introspect` reads SQLite, MySQL, MariaDB and PostgreSQL catalogs through the one-method `Database` interface:
  tables, columns (types, lengths, precision, nullability, defaults, unsigned, auto increment, comments, collations,
  generated expressions), primary keys, unique, plain, full-text and spatial indexes with their methods, foreign
  keys with their actions, views and stored procedures (MySQL, MariaDB, PostgreSQL).
- `Generator` writes Laravel Go migrations: one function per table, view and procedure, a separate migration for the
  foreign keys, merged `Timestamps()`, `SoftDeletes()`, `RememberToken()` and `ID()`, chained single-column indexes,
  raw SQL for what the schema builder cannot express, and a report of what it could not carry over.
- The options of `migrate:generate`: filename patterns, `--date`, `--default-index-names`, `--default-fk-names`,
  `--use-db-collation`, skip views, procedures and foreign keys, `--squash`, `--with-has-table`, and a template with
  `{{ package }}`, `{{ use }}`, `{{ function }}` and `{{ up }}` placeholders.
- `WriteFiles` writes the files and adds each migration to the `All` list in `migrations.go` (`AddToRegistry`),
  `InspectPackage` and `GenerateIn` avoid names the package already declares.
- Catalog queries are exported constants, and the row parsers are plain functions, so catalog rows are tested without
  a database.
