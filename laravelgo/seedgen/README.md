# laravelgo/seedgen

Generate [Laravel Go](https://laravel.com/go) seeders from the rows that are already in your database. A thin adapter
over the framework-independent [seedgen](../../seedgen) core module. Part of OzSuite for Go.

It is the **Laravel Go counterpart of [`orangehill/iseed`](https://github.com/orangehill/iseed)** (inverse seed
generator), by Tihomir Opacic and the Orange Hill Development contributors. The command is called `iseed`, takes the
same options and writes the same kind of file: delete the table, insert the rows in chunks.

A community package, not an official Laravel package. Laravel Go is pre-1.0, so its API may change; all framework code
lives in this module, the core does not depend on it.

## Install

```shell
go get github.com/ozkanozcan/ozsuite-go/laravelgo/seedgen
```

Requires Go 1.27 and Laravel Go v0.1.0 or newer; tested with v0.3.0. List the package in `bootstrap/app.go`:

```go
import (
	laravel "go.laravel.com"

	"github.com/ozkanozcan/ozsuite-go/laravelgo/seedgen"
)

func Options() laravel.Options {
	return laravel.Options{
		Packages: []laravel.Package{seedgen.New()},
		Seeders:  seeders.All, // database/seeders/seeders.go
	}
}
```

`seedgen.New` accepts functions that change the settings after they are read from the environment:

```go
seedgen.New(func(c *seedgen.Config) { c.ChunkSize = 100 })
```

## Generate seeders

```shell
laravel iseed users                  # database/seeders/users_table_seeder.go
laravel iseed users,posts            # one seeder per table
laravel iseed                        # one seeder for every table
laravel iseed users --max=10 --orderby=id --direction=desc --exclude=password
```

The generated file is a normal Laravel Go [seeder](https://laravel.com/go) function:

```go
package seeders

import (
	"context"

	"go.laravel.com/db"
)

// usersTableSeeder is an auto generated seeder for the `users` table.
func usersTableSeeder(ctx context.Context) error {
	if _, err := db.Table("users").Delete(ctx); err != nil {
		return err
	}

	if err := db.Table("users").Insert(ctx,
		db.Values{
			"id":    1,
			"email": "admin@example.com",
			"name":  "Admin User",
			"bio":   nil,
		},
	); err != nil {
		return err
	}

	return nil
}
```

Unless you pass `--noregister`, `iseed` also lists the seeder in the `All` slice of `database/seeders/seeders.go`
(created when it is missing), so `laravel db:seed` runs it. Put the markers `// iseed_start` and `// iseed_end` inside
`All` to choose where the entries go, as with `#iseed_start` in iSeed; `--clean` empties that section first.

```go
var All = []laravel.Seeder{
	// iseed_start
	{Name: "users_table_seeder", Run: usersTableSeeder},
	// iseed_end
}
```

Run one seeder with `laravel db:seed users_table_seeder`. The new files use the package of the Go files already in the
seeders directory (`seeders` for a new one).

### Options

| Option | Meaning |
| --- | --- |
| `[tables]` | Comma separated table names. Every table of the connection when omitted. |
| `--clean` | Empty the `// iseed_start` section of `seeders.go` first. |
| `--force` | Overwrite existing seeder files without asking. |
| `--database=NAME` | Read from this connection; the seeder writes to it too (`db.Connection(ctx, "NAME")`). |
| `--max=N` | Export at most N rows per table. |
| `--skip=N` | Skip N rows first; with `--max` and `--orderby` this pages through a big table. |
| `--chunksize=N` | Rows per `Insert`. Wide tables get smaller chunks so one statement never binds more than 30,000 values. |
| `--exclude=a,b` | Columns to leave out. |
| `--orderby=COL`, `--direction=asc\|desc` | Sort the rows. `COL` must be a column of the table. |
| `--where="SQL"` | A condition added to the query as written. It is not a bound parameter, so only pass text you trust. |
| `--classnameprefix=P`, `--classnamesuffix=S` | `users` becomes `users_table_seeder`; with `P` and `S` it is `p_users_table_s_seeder`. |
| `--prerun=EVENT`, `--postrun=EVENT` | Dispatch an event before or after the inserts. `EVENT` is a struct type, `import/path.Type` or `Type` for the seeders package; the event is its zero value. A comma separated list lines up with the tables, `--prerun=,app/events.B` skips the first. A failing listener stops the seeder. |
| `--skip-fk-checks` | Run the statements inside `schema.WithoutForeignKeyConstraints`. |
| `--reset-sequences` | After inserting, move the PostgreSQL sequence of `id` past the largest id (only runs on PostgreSQL). |
| `--noregister` | Write the file but do not touch `seeders.go`. |
| `--blob-format=hex\|base64\|escaped` | How binary columns are written. Defaults to `ISEED_BLOB_FORMAT`. |

`--noindex` and `--dumpauto` are accepted and ignored: a Go seeder lists its rows without indexes anyway, and seeders
are compiled with the application, so there is no autoloader to dump.

### What is written

Values keep their type, so the seeder behaves the same on every database:

- Text is a Go string literal. Quotes, backslashes, control characters and invisible or bidirectional Unicode marks are
  escaped; all other Unicode stays readable.
- `NULL` is `nil`, booleans are `true` or `false`, integers are plain literals (`int64(...)` beyond 32 bits), floats are
  the shortest text that reads back as the same number (`math.NaN()` and the infinities included).
- Binary data: hex (default) or base64 through a small helper function at the end of the file (named after the seeder,
  so seeders in one package never clash), or an escaped `[]byte("...")` literal.
- Times are `time.Date(...)` calls, in UTC or a fixed zone. On SQLite, which stores dates as text, a column declared
  `DATETIME` is read as a time by the driver and written back as one; other text stays text.
- Decimals, UUIDs and JSON are written as the text the database returns.

## Configuration

Settings are read from the environment. Put them in `.env`:

| Variable | Default | Meaning |
| --- | --- | --- |
| `ISEED_PATH` | `database/seeders` | Where seeders are written, relative to `APP_BASE_PATH` (`path` in iSeed). |
| `ISEED_CHUNK_SIZE` | `500` | Most rows in one `Insert` (`chunk_size` in iSeed). |
| `ISEED_STUB_PATH` | none | Directory with your own `seed.stub` (`stub_path` in iSeed). |
| `ISEED_BLOB_FORMAT` | `hex` | `hex`, `base64` or `escaped`. |

`Register` returns an error, so the application refuses to start, when a value is invalid.

### Custom stub

Put a `seed.stub` in the directory named by `ISEED_STUB_PATH`. It is Go source and may use these placeholders, which
each carry their own indentation and line breaks: `{{package}}`, `{{imports}}`, `{{function}}` (also `{{class}}`),
`{{table}}`, `{{connection}}` (empty or the `ctx = db.Connection(...)` statement), `{{statements}}` (connection,
delete and inserts, with the foreign key and sequence options applied), `{{insert_statements}}`, `{{prerun_event}}`,
`{{postrun_event}}` and `{{helpers}}`. Other text between double braces is left alone, an unknown lowercase placeholder
is an error, and the result must be valid Go. The built-in template is `seedgen.DefaultStub` in the core module.

## Use it from code

```go
seeder, err := seedgen.FromDatabase(ctx, "users",
	seedgen.ReadOptions{OrderBy: "id", Exclude: []string{"password"}},
	seedgen.Options{})
// seeder.File == "users_table_seeder.go", seeder.Source is gofmt'd Go.
```

Without a database, build the rows yourself with `seedgen.Generate(seedgen.Table{...}, seedgen.Options{})`.
`seedgen.ListTables(ctx)` lists the tables of the connection `ctx` carries.

## Differences from iSeed

- The seeder is a function `usersTableSeeder` in `users_table_seeder.go`, listed in `seeders.go`, not a class called
  from `DatabaseSeeder.php`. Its name for `db:seed` is `users_table_seeder`.
- `--prerun` and `--postrun` take a struct type, not an event name, because Laravel Go events are types. They are sent
  with `event.Dispatch`; a listener that returns an error stops the seeder (iSeed stops on `false`).
- `--skip-fk-checks` uses `schema.WithoutForeignKeyConstraints`. `db:seed` runs seeders in one transaction, and the
  framework cannot switch foreign key checks off on SQLite inside a transaction that is already open, so on SQLite
  delete child tables first (list them before their parents in `All`). On PostgreSQL it applies to `DEFERRABLE`
  constraints only. On MySQL and MariaDB it turns the session's foreign key checks off, as the framework does (not
  run against a real server here).
- `NULL` needs no type in Go: it is `nil` on every database.
- `--noindex` and `--dumpauto` have no effect (see above). `--blob-format` is new.
- Settings come from `ISEED_*` environment variables; there is no published config file.

## Coverage of orangehill/iseed

Estimated 90% of its feature surface, including the Laravel integration.

| Feature | Status |
| --- | --- |
| `iseed` command, one or many tables, all tables when omitted | done |
| `--clean`, `--force` (with the override question) | done |
| `--database`, `--max`, `--skip`, `--chunksize`, `--exclude` | done |
| `--orderby`, `--direction`, `--where` | done |
| `--classnameprefix`, `--classnamesuffix` | done (snake_case names, see above) |
| `--prerun`, `--postrun` (aligned with the tables) | done (event types) |
| `--skip-fk-checks`, `--reset-sequences` | done (see the SQLite note) |
| `--noregister` and registration in `DatabaseSeeder` | done (`seeders.go` `All` list, markers) |
| `--noindex`, `--dumpauto` | accepted, no effect (not applicable) |
| Config `path`, `chunk_size`, `stub_path` | done (`ISEED_*` variables) |
| Custom stub with placeholders | done (Go placeholders) |
| `TableNotFoundException` | done (`TableNotFoundError`) |
| Programmatic API (`Iseed::generateSeed`) | done (`Generate`, `FromDatabase`) |
| Service provider and package discovery | done (`laravel.Package`) |
| `composer dump-autoload`, Doctrine table listing, config publishing | not applicable |
| Event name strings and `Event::until` returning `false` | not done (types and errors instead) |

## Testing

```shell
go test ./...
```

The tests never use an external service. `TestGeneratedSeedersCompileAndRoundTrip` generates seeders from a SQLite
database, builds a separate module with them (offline, with the module cache), runs `go vet` and the seeders on an
empty database and compares the tables. Pass `-short` to skip it.

## Credits and license

Counterpart of [orangehill/iseed](https://github.com/orangehill/iseed) (BSD-2-Clause, Copyright (c) 2013 Orange Hill
Development); its notice is kept in [NOTICE](NOTICE). The code of this module is written from scratch.

MIT. See [LICENSE](LICENSE).
