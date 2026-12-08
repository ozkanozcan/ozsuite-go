# laravelgo/migrationgen

Generate [Laravel Go](https://laravel.com/go) migrations from an existing SQLite, PostgreSQL, MySQL or MariaDB
database with one command: `migrate:generate`. Tables, columns, defaults, indexes, foreign keys, views and stored
procedures become migration files in the framework's format, listed in `migrations.go`, ready for `migrate`.

This is the Laravel Go counterpart of
[kitloong/laravel-migrations-generator](https://github.com/kitloong/laravel-migrations-generator) by Kit Loong Liow.
It keeps the command, its option names and its filename patterns; the Go code is written from scratch, see
[NOTICE](NOTICE) for the original's license. Part of OzSuite for Go. A thin adapter over the framework-independent
[migrationgen](../../migrationgen) core module.

A community package, not an official Laravel package. Laravel Go is pre-1.0, so its API may change; all framework
code lives in this module, the core does not depend on it.

## Install

```shell
go get github.com/ozkanozcan/ozsuite-go/laravelgo/migrationgen
```

Requires Go 1.27 and Laravel Go v0.1.0 or newer; tested with v0.3.0. List the package in `bootstrap/app.go`:

```go
import (
	laravel "go.laravel.com"

	"github.com/ozkanozcan/ozsuite-go/laravelgo/migrationgen"
)

func Options() laravel.Options {
	return laravel.Options{
		Packages: []laravel.Package{migrationgen.New()},
	}
}
```

The generator is a development tool, so you may list it only in a build of your own, or behind a build tag.
`migrationgen.New` accepts functions that change the settings after they are read from the environment:

```go
migrationgen.New(func(c *migrationgen.Config) { c.Path = "database/generated" })
```

## Usage

```shell
go run . migrate:generate
```

For a database with these tables:

```sql
create table users (id bigint unsigned auto_increment primary key, name varchar(255) comment 'comment',
    email varchar(255) unique, email_verified_at timestamp null, password varchar(255),
    remember_token varchar(100), created_at timestamp null, updated_at timestamp null);

create table comments (id bigint unsigned auto_increment primary key, user_id bigint unsigned,
    title varchar(255), comment varchar(255) unique, created_at timestamp null, updated_at timestamp null,
    index comments_user_id_index (user_id),
    constraint comments_user_id_foreign foreign key (user_id) references users (id));
```

it writes `database/migrations/2026_12_02_101500_create_comments_table.go`. MySQL named the inline `unique` index
after its column, so the migration keeps that name; `--default-index-names` would chain `.Unique()` instead:

```go
package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createCommentsTable(ctx context.Context) error {
	return schema.Create(ctx, "comments", func(table *schema.Blueprint) {
		table.ID()
		table.BigInteger("user_id").Unsigned().Nullable().Index()
		table.String("title").Nullable()
		table.String("comment").Nullable()
		table.Timestamp("created_at").Precision(0).Nullable()
		table.Timestamp("updated_at").Precision(0).Nullable()

		table.Unique("comment").Name("comment")
	})
}
```

`..._create_users_table.go`, and, one second later so it runs after every table exists,
`2026_12_02_101503_add_foreign_keys_to_comments_table.go`:

```go
func addForeignKeysToCommentsTable(ctx context.Context) error {
	return schema.Alter(ctx, "comments", func(table *schema.Blueprint) {
		table.Foreign("user_id").References("users", "id")
	})
}
```

Each file's name is added to the `All` list in `database/migrations/migrations.go` (which is created when it does not
exist), as `make:migration` does. The function names are unique within the package, also against functions you
wrote. Views and stored procedures become migrations that run their `CREATE` statement with `db.Unprepared`.
Migrations are forward-only in Laravel Go, so there is no `down` part.

Interactively, the command asks whether to record the generated migrations in the `migrations` table, so `migrate`
does not run them against the database they came from, and which batch to use (0 by default). Pass `--skip-log` or
`--log-with-batch=0` to answer up front; without a terminal (or with `-n`) nothing is recorded.

### Options

| Option | Description |
| --- | --- |
| `[TABLES]` | Tables or views to generate, separated by commas: `users,posts,comments`. |
| `-c, --connection=` | The connection to read, default: the default connection. It must be in `config.Database.Connections`. |
| `-t, --tables=` | Same as the `TABLES` argument. |
| `-i, --ignore=` | Tables or views to leave out, separated by commas. The `migrations` table is always left out. |
| `-p, --path=` | Where to write, relative to the base path, default: `database/migrations`. |
| `--template-path=`, `-tp` | A template with `{{ package }}`, `{{ use }}`, `{{ function }}` and `{{ up }}` placeholders. |
| `--date=` | The migrations' date, such as `2026-12-02 10:30:00`. Views, procedures and foreign keys follow one second apart. Default: now, in UTC. |
| `--table-filename=` | Default `[datetime]_create_[name]_table.go`. |
| `--view-filename=` | Default `[datetime]_create_[name]_view.go`. |
| `--proc-filename=` | Default `[datetime]_create_[name]_proc.go`. |
| `--fk-filename=` | Default `[datetime]_add_foreign_keys_to_[name]_table.go`. |
| `--log-with-batch=` | Record the migrations in the `migrations` table with this batch, without asking. |
| `--default-index-names` | Do not keep the database's index names. |
| `--default-fk-names` | Do not keep the database's foreign key names. |
| `--use-db-collation` | Keep table and column charsets and collations. |
| `--skip-log` | Do not record the migrations. |
| `--skip-views` | Do not generate views. |
| `--skip-proc` | Do not generate stored procedures. |
| `--skip-foreign-keys` | Do not generate foreign keys. |
| `--squash` | Write everything into one migration, named after the database. |
| `--with-has-table` | Create each table only when `schema.HasTable` says it does not exist. |

A filename pattern must end in `.go`, contain `[name]` and have no path separator. A file that already
exists with the same name is replaced; generating again with the same `--date` is safe, the `All` list keeps one entry per migration.

### Configuration

| Variable | Default | PHP config key |
| --- | --- | --- |
| `MIGRATION_GENERATOR_PATH` | `database/migrations` | `migration_target_path` |
| `MIGRATION_GENERATOR_TABLE_FILENAME` | `[datetime]_create_[name]_table.go` | `filename_pattern.table` |
| `MIGRATION_GENERATOR_VIEW_FILENAME` | `[datetime]_create_[name]_view.go` | `filename_pattern.view` |
| `MIGRATION_GENERATOR_PROC_FILENAME` | `[datetime]_create_[name]_proc.go` | `filename_pattern.procedure` |
| `MIGRATION_GENERATOR_FK_FILENAME` | `[datetime]_add_foreign_keys_to_[name]_table.go` | `filename_pattern.foreign_key` |
| `MIGRATION_GENERATOR_TEMPLATE_PATH` | built-in template | `migration_template_path` |

See [.env.example](.env.example). `Register` returns an error, so the application refuses to start, when a pattern
is invalid. The same values are on `migrationgen.Config` (`Path`, `TableFilename`, `ViewFilename`,
`ProcedureFilename`, `ForeignKeyFilename`, `TemplatePath`). A custom template keeps the function's signature:

```go
// Generated from the legacy database.
package {{ package }}

{{ use }}

func {{ function }}(ctx context.Context) error {
{{ up }}
}
```

## Type mapping

Each column becomes the schema builder method that recreates it: `ID`, `Increments` and the other `*Increments`, the
integer sizes (with `.Unsigned()` on MySQL), `String` and `Char` with `.Length(..)`, the text sizes, `Float` with
`.Precision(..)`, `Double`, `Decimal`, `Boolean`, `Enum` (MySQL `enum`, and the check constraint that the framework
writes on PostgreSQL and SQLite), `Set`, `JSON`, `JSONB`, `Date`, `DateTime`, `Time`, `TimeTZ`, `Timestamp`, `Year`,
`Binary` with `.Length(..)` and `.Fixed()`, `UUID`, `Geometry`, `Geography` and `Vector`. `created_at` and
`updated_at` merge into `Timestamps()`, and `deleted_at` and `remember_token` use their shortcuts. Defaults,
`UseCurrent`, `UseCurrentOnUpdate`, `VirtualAs`, `StoredAs`, comments, single-column indexes (`.Unique()`,
`.Index()`, `.FullText()`, `.SpatialIndex()`, `.Primary()`) and index methods (`.Algorithm("gin")`) carry over.
Expression defaults are written in parentheses on SQLite, MySQL and MariaDB, which they require.

The schema builder has no method for some types. Those columns are added with a raw `ALTER TABLE .. ADD COLUMN`
after the table is created, any index on them follows, and the command lists each one:

| Database | Types added with raw SQL |
| --- | --- |
| PostgreSQL | `timestamp with time zone`, `inet`, `cidr`, `macaddr`, `interval`, `money`, `varchar` without a length, `numeric` without a precision, arrays such as `text[]`, user-defined types (enums, domains; create the type first), PostGIS subtypes such as `geometry(Point,4326)`, `tsvector` |
| MySQL, MariaDB | spatial subtypes (`point`, `linestring`, `polygon`, `multi*`, `geometrycollection`), `tinyblob`, `mediumblob`, `longblob`, `bit(n)` with n > 1 |
| SQLite | declared types outside the usual names, such as `money` |

Other things the command reports instead of carrying over: index prefix lengths and functional indexes on MySQL, an
auto-increment column that is only part of the primary key, and MySQL `timestamp` columns, which the framework's
`Timestamp` creates as `datetime`. PostgreSQL expression and partial indexes, and SQLite ones, are recreated with
their own `CREATE INDEX` statement. A foreign key with a `SET DEFAULT` action, which the builder has no method for,
is added with a raw `ALTER TABLE` (not possible on SQLite, where the action is left out and reported). `unsigned`
on a `decimal`, `float` or `double` column is not carried over.

The generator assumes the framework's default time precision of six digits: a `Timestamp` of another precision gets
an explicit `.Precision(n)`.

## Plain Go

The core module reads catalog rows through the `Database` interface and generates code without the framework, so you
may use it for other drivers and tools. In a Laravel Go application, `migrationgen.Introspect` and
`migrationgen.Generate` do both on a framework connection:

```go
generation, err := migrationgen.Generate(ctx, db.From(ctx), core.DefaultIntrospectOptions(), core.NewOptions(core.NowUTC()))
```

`migrationgen.ConnectionDatabase{Conn: conn}` is the core `Database` for a framework connection. See the
[core module](../../migrationgen) for the model, the generator and `WriteFiles`.

## Differences from the PHP package

- Migrations are Go files with one forward-only function each, as Laravel Go requires, and are listed in
  `migrations.go`. There is no `down`.
- The template placeholders are `{{ package }}`, `{{ use }}`, `{{ function }}` and `{{ up }}`.
- SQL Server is not supported, because Laravel Go has no SQL Server driver.
- `--skip-vendor` does not exist: package migrations are compiled into the binary and have no table list to skip.
- Table prefixes do not apply, because Laravel Go has none.
- Types without a schema builder method are added with raw SQL, as the PHP package does for user-defined types.

## Coverage of kitloong/laravel-migrations-generator

Estimated coverage: about **85%** of the package and its Laravel integration.

| Feature | Status |
| --- | --- |
| `migrate:generate` and its options (`TABLES`, `--connection`, `--tables`, `--ignore`, `--path`, `--template-path`, `--date`, the four filename options, `--log-with-batch`, `--default-index-names`, `--default-fk-names`, `--use-db-collation`, `--skip-log`, `--skip-views`, `--skip-proc`, `--skip-foreign-keys`, `--squash`, `--with-has-table`) | done |
| `--skip-vendor` | not applicable (no vendor migrations in Laravel Go) |
| Config file keys (`migration_template_path`, `migration_target_path`, `filename_pattern.*`) | done, as `MIGRATION_GENERATOR_*` variables and `Config` |
| Service provider and command registration | done (`laravel.Package`) |
| SQLite, PostgreSQL, MySQL, MariaDB | done |
| SQL Server | not applicable (no framework driver) |
| Columns: types, lengths, precision, nullability, defaults, unsigned, auto increment, comments, collations, generated columns | done; types without a builder method use raw SQL |
| Index kinds, composite indexes, index algorithms, custom names | done |
| Index prefix lengths, functional indexes | not done (reported; PostgreSQL and SQLite expression indexes use raw SQL) |
| Foreign keys with actions and names | done; `SET DEFAULT` with raw SQL |
| Views, stored procedures (MySQL, MariaDB, PostgreSQL) | done |
| Writing files, `migrations` table logging with batch, interactive questions | done |
| Squash, `hasTable` guard | done |
| `down` migrations | not applicable (forward-only) |
| Table prefix | not applicable |
| Domain-specific shortcuts (`morphs`, `foreignId` chains, `ipAddress`, `macAddress`, `ulid`) | not done (the underlying columns are generated) |

## Testing

```shell
go test ./...
```

The SQLite tests create a schema in the framework's in-memory database, run `migrate:generate`, compare the output
with the snapshot in `snapshots/sqlite`, run that snapshot as the application's migrations on a fresh database (the
snapshot is compiled into the test) and check that generating again gives the same files. MySQL and PostgreSQL
introspection is tested on catalog rows in the form those servers return them in the core module; their generated
snapshots are compiled here, run on a recording connection and their SQL is checked. No external database is needed.
Set `UPDATE_SNAPSHOTS=1` to rewrite the snapshots.

## License

MIT. See [LICENSE](LICENSE). The original PHP package's license is in [NOTICE](NOTICE).
