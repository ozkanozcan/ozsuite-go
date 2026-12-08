# laravelgo/uuid

UUIDs for [Laravel Go](https://laravel.com/go): model keys and columns that fill themselves with the UUID version you
choose, binary (16 byte) and SQL Server storage, a validation rule and migration helpers. A thin adapter over the
framework-independent [uuid](../../uuid) core module. Part of OzSuite for Go.

It is the Go counterpart of the PHP package [`webpatser/laravel-uuid`](https://github.com/webpatser/laravel-uuid) (and
its generator [`webpatser/uuid`](https://github.com/webpatser/uuid)): `HasUuids`, `HasBinaryUuids`, `UuidCast`,
`BinaryUuidCast` and `BinaryUuidMigrations`. The `Str` macros are plain functions in the core module.

This is a community package, not an official Laravel package. Laravel Go is pre-1.0, so its API may change; all
framework code lives in this module, the core does not depend on it.

## Install

```shell
go get github.com/ozkanozcan/ozsuite-go/laravelgo/uuid
```

Requires Go 1.27 and Laravel Go v0.1.0 or newer; tested with v0.3.0. List the package in `bootstrap/app.go`:

```go
import (
	laravel "go.laravel.com"

	"github.com/ozkanozcan/ozsuite-go/laravelgo/uuid"
)

func Options() laravel.Options {
	return laravel.Options{
		Packages: []laravel.Package{uuid.New()},
	}
}
```

`uuid.New` accepts functions that change the settings after they are read from the environment:

```go
uuid.New(func(c *uuid.Config) { c.Version = 4 })
```

The package is optional for the hooks: without it models get the defaults (version 7, random node).

## Configuration

Put the settings in `.env` (see [.env.example](.env.example)).

| Variable | Default | Meaning |
| --- | --- | --- |
| `UUID_VERSION` | `7` | The version a field generates when it does not choose one: 1, 4, 6, 7 or 8. Versions 3 and 5 need a name, so they are chosen per field. |
| `UUID_NODE` | random | Node of version 1 and 6 values, 12 hexadecimal digits. |

`Register` returns an error, so the application refuses to start, when a value is invalid.

## Models

Laravel Go generates a version 7 key for a `uuid.UUID` ID field (and a string ID tagged `db:",uuid"`) by itself. Use this
package when you want another version, a binary key, a UUID column that is not the key, or the PHP traits' helpers.

Implement `Uuidable` on the pointer receiver and forward the `Creating` hook. This is `HasUuids`:

```go
type User struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	// ...
}

func (u *User) UuidFields() []uuid.Field { return []uuid.Field{uuid.Text(&u.ID)} }

func (u *User) Creating(ctx context.Context) error { return uuid.Creating(ctx, u) }
```

`model.Create(ctx, &User{Name: "Ada"})` stores a version 7 key. A field that already has a value is kept, like in PHP.

### Field types

| Constructor | Go field | Column | PHP |
| --- | --- | --- | --- |
| `uuid.Text(&s)` | `string` | char(36), varchar, text, native `uuid` | `HasUuids` |
| `uuid.Value(&u)` | `uuid.Uuid` | the same, as text | `UuidCast` |
| `uuid.Binary(&b)` | `uuid.BinaryUuid` | BINARY(16), BLOB, bytea | `HasBinaryUuids`, `BinaryUuidCast` |
| `uuid.SqlServer(&g)` | `uuid.SqlServerGuid` | uniqueidentifier bytes | `Uuid::toSqlServerBinary()` |
| `uuid.Bytes(&raw)` | `[]byte` | 16 byte binary | |
| `uuid.Array(&a)` | any `[16]byte` type, such as `github.com/google/uuid`'s | | |

`uuid.Uuid`, `BinaryUuid` and `SqlServerGuid` are also plain column types: they scan, bind and marshal to JSON as the text
form, and bind as a route parameter, so `model.FromRoute` resolves `/documents/{document}` for a `BinaryUuid` key (a text
that is not a UUID is a 404, as the PHP trait's route binding).

### Choosing the version

```go
func (d *Document) UuidFields() []uuid.Field {
	return []uuid.Field{
		uuid.Binary(&d.ID),                              // the default, version 7
		uuid.Value(&d.PublicID).WithVersion(4),          // random, for public links
		uuid.Text(&d.Ref).WithGenerator(func(ctx context.Context) (uuid.Uuid, error) {
			return uuid.Generate(5, uuid.WithName(d.Slug), uuid.WithNamespace(uuid.NSURL))
		}),
	}
}
```

`WithVersion` is the PHP trait's `newUniqueId()` override; `WithGenerator` covers name based UUIDs and anything else.

### Helpers

The PHP traits' methods work on the first field of `UuidFields`:

| PHP | Go |
| --- | --- |
| `getUuidVersion()` | `uuid.UuidVersion(m)` |
| `usesOrderedUuids()` | `uuid.UsesOrderedUuids(m)` |
| `getUuidTimestamp()` | `uuid.UuidTimestamp(m)` |
| `getUuidAsString()` | `uuid.UuidAsString(m)` |
| `setUuidFromString($uuid)` | `uuid.SetUuidFromString(m, s)` |
| `newRandomUuid()`, `newOrderedUuid()`, `newTimeBasedUuid()` | `uuid.From(ctx).New(4)`, `New(7)`, `New(1)` |
| `getRouteKey()`, `resolveRouteBindingQuery()` | built in: a `BinaryUuid` is text in URLs and routes |

Hooks run for `model.Create` and friends. Writes that run no hooks (`model.InsertMany`, `model.Upsert`) do not fill UUIDs:
generate them yourself with `uuid.From(ctx).New(7)`.

## Migrations

`BinaryUuidMigrations` becomes three Blueprint helpers:

```go
schema.Create(ctx, "documents", func(t *db.Blueprint) {
	uuid.BinaryPrimary(t, "id")                        // addBinaryUuidPrimary
	uuid.BinaryColumn(t, "owner_id").Nullable().Index() // addBinaryUuidColumn
	uuid.BinaryForeign(t, "folder_id", "folders", "id").CascadeOnDelete() // addBinaryUuidForeign
	t.String("title")
})
```

A binary column is BINARY(16) on MySQL and MariaDB, bytea on PostgreSQL and BLOB on SQLite. The core module's
`ConversionSQL(table, column, driver)` returns the SQL for converting an existing text column.

## Validation rule

`uuid.Valid` accepts the 8-4-4-4-12 form, like `Uuid::validate` (the PHP package ships no rule of its own; Laravel's
built-in `uuid` rule is the closest, and this one adds a version restriction). An empty value passes, so combine it with
`rule.Required` when the field is mandatory:

```go
func (f *ShowDocument) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.ID, rule.Required, uuid.Valid{}),
		rule.Field(&f.Token, uuid.Valid{Versions: []int{4}}),
		rule.Field(&f.Parent, uuid.Valid{Versions: []int{6, 7}, NotNil: true}),
	)
}
```

## Error handling

The core sentinels are re-exported: `ErrInvalidUuid`, `ErrInvalidLength`, `ErrInvalidGuid`, `ErrNameRequired`,
`ErrNamespaceRequired`, `ErrUnsupportedVersion`, `ErrInvalidVersion`. Match them with `errors.Is`. See the core README for
the PHP differences.

## Testing

Tests run the real package through `laraveltest` against in-memory SQLite, including string, binary and SQL Server keys and
route binding:

```go
ctx := laraveltest.New(t, laravel.Options{
	Drivers:  []db.Driver{sqlite.Driver},
	Packages: []laravel.Package{uuid.New()},
	Env:      config.NewEnv(map[string]string{"DATABASE_URL": "sqlite::memory:"}),
}, laraveltest.RefreshDatabase).Context()
```

## Support and custom work

This package is built and maintained by [Özkan Özcan](https://ozkanozcan.com). See it running in the
[live demo](https://godemo.ozkanozcan.com).

Need a fix sooner, a custom feature, a port of another Laravel package, or a project moved to Laravel Go?
[Hire me](https://ozkanozcan.com/laravel-rust/?utm_source=github&utm_medium=readme&utm_campaign=ozsuite-go-uuid): I reply within one working day.

## License

MIT.
