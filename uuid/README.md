# uuid

UUIDs for Go: versions 1, 3, 4, 5, 6, 7 and 8 per RFC 4122 and RFC 9562, lenient and strict parsing, field accessors,
binary (16 byte) storage and SQL Server GUID byte order. Standard library only, no framework and no database needed.
Part of OzSuite for Go. It is the Go counterpart of the `laravel-uuid` Rust crate.

It corresponds to the PHP packages [`webpatser/uuid`](https://github.com/webpatser/uuid) (the generator and parser) and
[`webpatser/laravel-uuid`](https://github.com/webpatser/laravel-uuid) (the `Str` macros, `HasUuids`, `HasBinaryUuids`,
the casts and the binary migration helpers). The Laravel Go integration lives in the separate
[laravelgo/uuid](../laravelgo/uuid) module, so you only pull the framework if you use it.

This is a community package, not an official Laravel package.

**Laravel Go compatibility:** the adapter module [laravelgo/uuid](../laravelgo/uuid) requires Laravel Go v0.3.0
since v0.1.1.

## Install

```shell
go get github.com/ozkanozcan/ozsuite-go/uuid
```

Requires Go 1.24. No third-party dependencies.

## Usage

```go
import "github.com/ozkanozcan/ozsuite-go/uuid"

id := uuid.V7()   // time ordered, the right choice for database keys
id = uuid.V4()    // random
id, err := uuid.V5(uuid.NSDNS, "example.com") // name based, SHA-1 (V3 is MD5)
id, err = uuid.Generate(3, uuid.WithName("example.com"), uuid.WithNamespace(uuid.NSURL))

id.String()      // "019d05e8-dfa1-7009-a8f7-4e1c868ccfa4"
id.Hex()         // "019d05e8dfa17009a8f74e1c868ccfa4"
id.URN()         // "urn:uuid:019d05e8-..."
id.Bytes()       // 16 bytes
id.Version()     // 7
id.Variant()     // 1 (RFC 4122 and RFC 9562)
secs, ok := id.Time()  // Unix seconds with a fraction, versions 1, 6 and 7 only
node, ok := id.Node()  // 12 hex digits, versions 1 and 6 only

parsed, err := uuid.Parse("550e8400-e29b-41d4-a716-446655440000") // strict 8-4-4-4-12
parsed, err = uuid.Import("urn:uuid:550E8400E29B41D4A716446655440000") // lenient, like PHP
uuid.Validate("550e8400-e29b-41d4-a716-446655440000") // true
uuid.Compare(a, b) // equal, ignoring case, braces and the urn prefix
```

A `uuid.Uuid` is a comparable `[16]byte` value: it works as a map key, marshals to JSON as its text form and implements
`driver.Valuer` and `sql.Scanner` (stored as text, or as a native `uuid` column on PostgreSQL).

### Versions

| Version | Constructor | Notes |
| --- | --- | --- |
| 1 | `V1(node)` | Time based. An empty node is random with the multicast bit set. |
| 3 | `V3(namespace, name)` | MD5. An empty name is an error. |
| 4 | `V4()` | Random. |
| 5 | `V5(namespace, name)` | SHA-1. |
| 6 | `V6(node)` | RFC 9562 field order: sorts by creation time. |
| 7 | `V7()` | 48 bit Unix milliseconds, a 12 bit counter and random bits. |
| 8 | `V8(data)` | Custom: nil data is random, 16 bytes are used as they are, other data is hashed with SHA-256. |
| 2 | | Not supported. `Generate(2)` returns `ErrUnsupportedVersion`. |

`Generate(version, opts...)` is `Uuid::generate($ver, $node, $ns)`, with the options `WithNode`, `WithNodeBytes`,
`WithName`, `WithNamespace` and `WithData`.

**Ordering.** Version 1 and 6 values come from a process-wide clock that never repeats or goes back (one 100 ns tick
more than the last value when the clock has not moved), so they are unique and a version 6 value always sorts after the
previous one. Version 7 values use the 12 bit `rand_a` field as a counter within a millisecond; when it overflows, the
timestamp moves one millisecond ahead, and a clock that goes backwards never lowers the timestamp. Values from one
process therefore sort in creation order. Across processes and machines only the timestamp orders them.

### Binary storage and SQL Server

```go
b := id.Bytes()                       // 16 bytes for BINARY(16), BLOB, bytea
id, err := uuid.FromBytes(b)

bin := uuid.NewBinaryUuid(id)         // a column type: stores 16 bytes, JSON and URLs show the text
guid := uuid.NewSqlServerGuid(id)     // stores the 16 bytes in SQL Server's mixed byte order

sqlText := id.ToSqlServer()           // "825B076B-44EC-E511-80DC-00155D0ABC54" style, uppercase
id, err = uuid.ImportFromSqlServer("825B076B-44EC-E511-80DC-00155D0ABC54") // 6b075b82-ec44-11e5-80dc-00155d0abc54
id.ToSqlServerBinary()
```

`BinaryUuid` also reads the text form, so a column can be migrated gradually (the behavior of `BinaryUuidCast`).
`ConversionSQL(table, column, driver)` returns the step by step SQL for converting a text column to a binary one, and
`DatabaseInfo(driver)` says how a driver stores a binary UUID.

## PHP to Go

| PHP | Go |
| --- | --- |
| `Uuid::generate(1..8, $node, $ns)` | `Generate(version, opts...)` |
| `Uuid::v4()`, `Uuid::v7()` | `V4()`, `V7()` |
| `Uuid::generate(1)`, `(6)`, `(8, $data)` | `V1(node)`, `V6(node)`, `V8(data)` |
| `Uuid::generate(3, $name, $ns)`, `(5, ...)` | `V3(ns, name)`, `V5(ns, name)` |
| `Uuid::nil()`, `Uuid::NIL` | `Nil()`, `NIL` |
| `Uuid::NS_DNS`, `NS_URL`, `NS_OID`, `NS_X500` | `NSDNS`, `NSURL`, `NSOID`, `NSX500` |
| `Uuid::import($s)` (lenient) | `Import(s)`; strict: `Parse(s)`; bytes: `FromBytes(b)` |
| `Uuid::validate($s)` | `Validate(s)` |
| `Uuid::compare($a, $b)` | `Compare(a, b)` |
| `Uuid::isNilUuid($u)`, `$uuid->isNil()` | `IsNilUuid(s)`, `u.IsNil()` |
| `->string`, `->hex`, `->bytes`, `->urn` | `String()`, `Hex()`, `Bytes()`, `URN()` |
| `->version`, `->variant` | `Version()`, `Variant()` |
| `->time`, `->node` (`null` when not applicable) | `Time()`, `Node()` (second result `false`) |
| `->uuid_ordered` | `UUIDOrdered()` |
| `Uuid::importFromSqlServer`, `toSqlServer`, `toSqlServerBinary` | `ImportFromSqlServer`, `ToSqlServer`, `ToSqlServerBinary` |
| `Str::fastUuid()` | `FastUuid()` |
| `Str::fastOrderedUuid()` | `FastOrderedUuid()` |
| `Str::fastIsUuid($s)` | `FastIsUuid(s)` |
| `Str::timeBasedUuid()`, `reorderedTimeUuid()`, `customUuid($d)` | `TimeBasedUuid()`, `ReorderedTimeUuid()`, `CustomUuid(d)` |
| `Str::nameUuidMd5($n, $ns)`, `nameUuidSha1` | `NameUuidMd5(n, ns)`, `NameUuidSha1(n, ns)` (empty namespace is `NSDNS`) |
| `Str::uuidVersion($s)`, `uuidTimestamp($s)` | `UuidVersion(s)`, `UuidTimestamp(s)` (second result `false` for invalid input) |
| `Str::nilUuid()`, `isNilUuid($s)` | `NilUuid()`, `IsNilUuid(s)` |
| `Str::fastBinaryUuid()`, `fastBinaryOrderedUuid()` | `FastBinaryUuid()`, `FastBinaryOrderedUuid()` |
| `Str::uuidToBinary($s)`, `binaryToUuid($b)`, `isValidBinaryUuid($b)` | `UuidToBinary(s)`, `BinaryToUuid(b)`, `IsValidBinaryUuid(b)` |
| `Str::binaryTimeBasedUuid()`, `binaryReorderedTimeUuid()`, `binaryCustomUuid($d)` | `BinaryTimeBasedUuid()`, `BinaryReorderedTimeUuid()`, `BinaryCustomUuid(d)` |
| `Str::uuidFromSqlServer`, `uuidToSqlServer`, `uuidToSqlServerBinary`, `sqlServerBinaryToUuid`, `isSqlServerGuid` | the same names in `CamelCase` |
| `UuidCast` | `Uuid` (a column type) |
| `BinaryUuidCast` | `BinaryUuid` |
| SQL Server `uniqueidentifier` helpers | `SqlServerGuid` |
| `BinaryUuidMigrations::getConversionSql`, `getDatabaseInfo` | `ConversionSQL`, `DatabaseInfo` |

The model traits `HasUuids` and `HasBinaryUuids`, the validation rule and the migration column helpers are in the
[Laravel Go adapter](../laravelgo/uuid).

### Differences from PHP

- Errors are values: `Parse`, `V3`, `V5`, `FromBytes` and the conversion helpers return an error where PHP throws.
  `IsNilUuid`, `UuidVersion` and `UuidTimestamp` report invalid input as `false` instead.
- `Import` takes text only. PHP also treats any 16 character string as raw bytes; use `FromBytes` for that.
- Version 7 puts the full 12 bit counter into `rand_a`. PHP's layout loses the top four bits of its counter to the
  version nibble, and wraps back to 0 inside a millisecond, which breaks ordering; here an overflow moves the timestamp.
- Version 1 and 6 timestamps never repeat in one process. PHP draws a random clock sequence per value, so two values
  made in the same microsecond are not ordered.
- `V8(data)` takes bytes. PHP also accepts any value and hashes `serialize($data)`, which has no Go counterpart.
- `Time()` returns a `float64` like PHP; it has about microsecond precision for versions 1 and 6.

## Not ported

- `Uuid::benchmark()`: use `go test -bench`.
- `BinaryUuidMigrations::getMigrationStub()`: it writes a PHP migration file. The Laravel Go adapter has Blueprint
  helpers instead.
- The `Uuid` facade and service provider auto-discovery: Go has no facades; the adapter registers a service.
- `Str::macro`: Go has no macros. The helpers are plain functions, and a Go `Uuid` needs no replacement for Laravel's
  `Str::uuid()`.

## Error handling

All errors are sentinels, so use `errors.Is`: `ErrInvalidUuid`, `ErrInvalidLength`, `ErrInvalidGuid`, `ErrNameRequired`,
`ErrNamespaceRequired`, `ErrUnsupportedVersion`, `ErrInvalidVersion`.

## Testing

```shell
go test -race ./...
```

The tests need no network or database. They cover the RFC 4122 and RFC 9562 vectors, version and variant bits of every
version, strict ordering of versions 6 and 7 across goroutines, parsing and validation, binary and SQL Server round
trips and the column types.

## Support and custom work

This package is built and maintained by [Özkan Özcan](https://ozkanozcan.com). See it running in the
[live demo](https://godemo.ozkanozcan.com).

Need a fix sooner, a custom feature, a port of another Laravel package, or a project moved to Laravel Go?
[Hire me](https://ozkanozcan.com/laravel-rust/?utm_source=github&utm_medium=readme&utm_campaign=ozsuite-go-uuid): I reply within one working day.

## License

MIT. See [LICENSE](LICENSE).
