# migrationgen

Generate [Laravel Go](https://laravel.com/go) migrations from an existing SQLite, PostgreSQL, MySQL or MariaDB
database. The framework-independent core of OzSuite's migration generator: it uses only the Go standard library, and
reads catalogs through a one-method interface, so it works with any database client. Part of OzSuite for Go.

This is the Laravel Go counterpart of
[kitloong/laravel-migrations-generator](https://github.com/kitloong/laravel-migrations-generator) by Kit Loong Liow,
written from scratch; see [NOTICE](NOTICE) for the original's license. A community package, not an official Laravel
package.

In a Laravel Go application use the adapter, [laravelgo/migrationgen](../laravelgo/migrationgen): it adds the
`migrate:generate` command, the configuration and a `Database` for framework connections.

**Laravel Go compatibility:** the adapter module [laravelgo/migrationgen](../laravelgo/migrationgen) requires Laravel Go v0.3.0
since v0.1.1.

## Install

```shell
go get github.com/ozkanozcan/ozsuite-go/migrationgen
```

Requires Go 1.24.

## Usage

```go
import m "github.com/ozkanozcan/ozsuite-go/migrationgen"

// 1. Read the schema through your own client: implement m.Database (Driver and Select).
schema, err := m.Introspect(ctx, database, m.DefaultIntrospectOptions())

// 2. Generate migrations.
options := m.NewOptions(m.NowUTC())
options.Squash = true
generation, err := m.NewGenerator(options).GenerateIn(schema, "database/migrations")

// 3. Write the files and add them to the All list in migrations.go.
written, err := m.WriteFiles("database/migrations", generation)
for _, note := range generation.Notes {
	fmt.Println(note.Object, note.Message) // what could not be carried over exactly
}
```

`Database` runs one query and returns text rows. Every catalog query uses `?` placeholders; `Rebind(driver, query)`
rewrites them to `$1`, `$2` for PostgreSQL. The catalog queries are exported constants (`SQLiteColumnsQuery`,
`MySQLIndexesQuery`, `PostgresForeignKeysQuery`, ...) and the row parsers are plain functions (`SQLiteTable`,
`MySQLTable`, `PostgresTable`, `MySQLColumn`, `ParsePostgresDefault`, ...), so you may also test with rows copied
from a server.

You may build a `Schema` by hand and generate from it, without a database:

```go
table := m.NewTable("tags")
id := m.NewColumn("id", m.Integer(m.SizeBig))
id.AutoIncrement = true
table.Columns = append(table.Columns, id, m.NewColumn("name", m.String(100)))

schema := &m.Schema{Driver: m.Postgres, Tables: []m.Table{table}}
migration, err := m.NewGenerator(m.NowOptions()).TableMigration(m.Postgres, &schema.Tables[0])
```

which produces:

```go
package migrations

import (
	"context"

	"go.laravel.com/schema"
)

func createTable(ctx context.Context) error {
	return schema.Create(ctx, "tags", func(table *schema.Blueprint) {
		table.ID()
		table.String("name").Length(100)
	})
}
```

The generated code imports `go.laravel.com/schema` and `go.laravel.com/db`, but this module does not: the code is
text. The `Options` mirror the options of `migrate:generate`: filename patterns (`[datetime]`, `[name]`),
`DefaultIndexNames`, `DefaultFKNames`, `UseDBCollation`, `SkipViews`, `SkipProcedures`, `SkipForeignKeys`, `Squash`,
`WithHasTable`, a `Template` with `{{ package }}`, `{{ use }}`, `{{ function }}` and `{{ up }}` placeholders, a
`Package` name and `ReservedFunctions`. `ParseDate` reads the `--date` option.

Errors match sentinels with `errors.Is`: `ErrInvalidPattern`, `ErrInvalidTemplate`, `ErrInvalidDate`, `ErrQuery`,
`ErrMissingColumn`, `ErrFormat`, `ErrRegistry`, `ErrUnsupportedDriver`. The library does not panic for expected
errors.

## What is covered

The type mapping, what becomes raw SQL, what is reported, and the coverage of the PHP package are in the adapter's
[README](../laravelgo/migrationgen/README.md). The core covers the same ground: introspection of the four databases,
the generator, filename patterns and the migrations list. Estimated coverage of the PHP package, with its Laravel
integration in the adapter: about 85%.

## Testing

```shell
go test ./...
```

Introspection is tested on catalog rows in the form each server returns them (the queries cast every value to
text), through a fake `Database`. The MySQL and PostgreSQL output is compared with the golden files in `testdata`
(set `UPDATE_SNAPSHOTS=1` to rewrite them); the adapter compiles those files against the framework. No external
database is needed.

## Support and custom work

This package is built and maintained by [Özkan Özcan](https://ozkanozcan.com). See it running in the
[live demo](https://godemo.ozkanozcan.com).

Need a fix sooner, a custom feature, a port of another Laravel package, or a project moved to Laravel Go?
[Hire me](https://ozkanozcan.com/laravel-rust/?utm_source=github&utm_medium=readme&utm_campaign=ozsuite-go-migrationgen): I reply within one working day.

## License

MIT. See [LICENSE](LICENSE). The original PHP package's license is in [NOTICE](NOTICE).
