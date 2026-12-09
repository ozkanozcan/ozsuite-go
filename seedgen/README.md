# seedgen

Generate [Laravel Go](https://laravel.com/go) seeders from rows that are already in a database. Framework-free core
module of OzSuite for Go: it turns column names and Go values into seeder source, and edits the text of a
`seeders.go` file. It imports only the standard library.

It is the **Laravel Go counterpart of [`orangehill/iseed`](https://github.com/orangehill/iseed)** (inverse seed
generator), by Tihomir Opacic and the Orange Hill Development contributors. The `iseed` console command that reads the
rows from a database lives in the adapter module [laravelgo/seedgen](../laravelgo/seedgen).

A community package, not an official Laravel package.

**Laravel Go compatibility:** the adapter module [laravelgo/seedgen](../laravelgo/seedgen) requires Laravel Go v0.3.0
since v0.1.1.

## Install

```shell
go get github.com/ozkanozcan/ozsuite-go/seedgen
```

Requires Go 1.24. The generated code needs `go.laravel.com`, this module does not.

## Usage

```go
table := seedgen.Table{
	Name:    "users",
	Columns: []string{"id", "name", "bio"},
	Rows: [][]any{
		{int64(1), "Ada", nil},
		{int64(2), "Grace", "Rear Admiral"},
	},
}

seeder, err := seedgen.Generate(table, seedgen.Options{})
if err != nil {
	return err
}
// seeder.Name   "users_table_seeder"  (the name for db:seed)
// seeder.File   "users_table_seeder.go"
// seeder.Source the gofmt'd source
```

List it in `database/seeders/seeders.go`:

```go
current, _ := os.ReadFile("database/seeders/seeders.go")
if len(current) == 0 {
	current = []byte(seedgen.NewSeedersFile("seeders"))
}
edited, err := seedgen.AddSeeder(current, seeder) // idempotent, honors // iseed_start and // iseed_end
```

## Options

`seedgen.Options` mirrors the options of `php artisan iseed`; the zero value is valid.

| Field | Meaning |
| --- | --- |
| `Package` | Package clause (default `seeders`). |
| `Prefix`, `Suffix` | `--classnameprefix` and `--classnamesuffix`: `users` becomes `users_table_seeder`. |
| `Connection` | The seeder writes to this named connection (`db.Connection`). |
| `ChunkSize` | Rows per `Insert` (default 500, smaller for wide tables so one statement binds at most 30,000 values). |
| `Prerun`, `Postrun` | An event struct, `import/path.Type` or `Type`, dispatched before and after. |
| `SkipFKChecks` | Wrap the statements in `schema.WithoutForeignKeyConstraints`. |
| `ResetSequences` | Move the PostgreSQL sequence of `id` past the largest id. |
| `BlobFormat` | `BlobHex` (default), `BlobBase64` or `BlobEscaped`. |
| `Stub` | A custom template; see `seedgen.Placeholders` and `seedgen.DefaultStub`. |

## Values

`nil` is NULL; `bool`, integers and floats are literals (`int64(...)` beyond 32 bits, so the code is right on 32-bit
platforms; `math.NaN()` and the infinities); `string` is a Go literal that keeps readable Unicode and escapes control
characters and invisible or bidirectional marks; `[]byte` is binary data (a `nil` slice is NULL, an empty slice an empty
value); `time.Time` is `time.Date(...)`. Pointers, named basic types and `database/sql/driver.Valuer` values (such as
`sql.NullString`) are written as what they hold. Anything else is `ErrUnsupportedValue`. Table, column and connection
names only ever appear inside string literals.

## Coverage of orangehill/iseed

Estimated 90% of the feature surface; the PHP package's Laravel integration is in the adapter. See the
[adapter README](../laravelgo/seedgen/README.md#coverage-of-orangehilliseed) for the feature table.

| Feature | Status |
| --- | --- |
| Seeder source from rows: delete, chunked inserts, typed values | done |
| Seeder naming with prefix and suffix | done |
| Pre and post run events, foreign key and sequence options | done |
| Custom stub with placeholders | done |
| Registering in the seeders list, `--clean` section | done |
| Reading rows from a database, the console command, configuration | in the adapter |

## Credits and license

Counterpart of [orangehill/iseed](https://github.com/orangehill/iseed) (BSD-2-Clause, Copyright (c) 2013 Orange Hill
Development); its notice is kept in [NOTICE](NOTICE). The code of this module is written from scratch.

MIT. See [LICENSE](LICENSE).

## Support and custom work

This package is built and maintained by [Özkan Özcan](https://ozkanozcan.com). See it running in the
[live demo](https://godemo.ozkanozcan.com).

Need a fix sooner, a custom feature, a port of another Laravel package, or a project moved to Laravel Go?
[Hire me](https://ozkanozcan.com/laravel-rust/?utm_source=github&utm_medium=readme&utm_campaign=ozsuite-go-seedgen): I reply within one working day.
