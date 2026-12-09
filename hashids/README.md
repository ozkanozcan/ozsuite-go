# hashids

[Hashids](https://hashids.org) for Go, in pure Go with the standard library only. Ids are identical to the ones PHP
produces for the same salt, minimum length and alphabet, so an application moving from PHP keeps its URLs. Part of
OzSuite for Go.

It corresponds to the PHP package [`vinkla/hashids`](https://github.com/vinkla/hashids) (and its Laravel wrapper
`vinkla/laravel-hashids`): the algorithm is a port of `hashids/hashids`, and the named connections mirror
`HashidsManager`. The Laravel Go integration lives in the separate [laravelgo/hashids](../laravelgo/hashids) module, so
you only pull the framework if you use it.

This is a community package, not an official Laravel package.

Hashids is obfuscation, not encryption: do not use it to protect sensitive data. The newer [Sqids](https://sqids.org)
algorithm fixes known Hashids weaknesses; use this package when ids must match an existing Hashids deployment.

**Laravel Go compatibility:** the adapter module [laravelgo/hashids](../laravelgo/hashids) requires Laravel Go v0.3.0
since v0.1.1.

## Install

```shell
go get github.com/ozkanozcan/ozsuite-go/hashids
```

Requires Go 1.24. No third-party dependencies.

## Usage

```go
import "github.com/ozkanozcan/ozsuite-go/hashids"

h, err := hashids.New("this is my salt", 0, "") // salt, minimum length, alphabet ("" = default)
if err != nil {
	return err
}

id := h.EncodeOne(12345)             // "NkK9"
id, err = h.Encode([]uint64{1, 2, 3}) // "laHquq"
n, err := h.DecodeOne("NkK9")        // 12345
numbers, err := h.Decode("laHquq")   // []uint64{1, 2, 3}

hex, err := h.EncodeHex("507f1f77bcf86cd799439011") // MongoDB ObjectId and similar
back, err := h.DecodeHex(hex)                        // lowercase
```

With a minimum length, ids are padded: `hashids.New("this is my salt", 8, "")` encodes 1 as `gB0NV05e`.
A `*Hashids` is immutable and safe for concurrent use.

### Named connections

`Manager` is the counterpart of `HashidsManager` in `vinkla/laravel-hashids`:

```go
m, err := hashids.NewManager(hashids.ManagerConfig{
	Default: "main", // empty also means "main"
	Connections: map[string]hashids.ConnectionConfig{
		"main":        {Salt: os.Getenv("HASHIDS_SALT")},
		"alternative": {Salt: "another salt", Length: 10},
	},
})

m.EncodeOne(42)                    // default connection
alt, err := m.Connection("alternative")
alt.EncodeOne(42)
```

Every connection is built up front, so a bad alphabet fails at startup rather than at the first request.

## PHP compatibility

`vectors_test.go` holds the vectors of the PHP library's test suite (default and custom salt, length and alphabet, hex,
32 and 64-bit limits, multibyte alphabets and salts, padding). Like PHP, the algorithm works on Unicode characters.

Differences from PHP:

- Numbers are `uint64`. PHP returns decimal strings above `PHP_INT_MAX`; here values up to `math.MaxUint64` work and
  larger ones are refused instead of wrapping.
- Invalid input returns an error instead of an empty array or string.
- The alphabet must have at least 16 unique characters and no spaces (the PHP rule), and the minimum length cannot be
  negative.

## Error handling

All errors are sentinels, so use `errors.Is`:

| Error | When |
| --- | --- |
| `ErrInvalidConfig` | Wraps every configuration error from `New`, `NewConnection`, `NewManager`. |
| `ErrAlphabetTooShort`, `ErrAlphabetHasSpace`, `ErrNegativeLength` | The reason, wrapped together with `ErrInvalidConfig`. |
| `ErrUnknownConnection` | A connection name, or the default, is not configured. |
| `ErrInvalidID` | An id could not have been produced by this instance (wrong salt, tampering, foreign characters, overflow). |
| `ErrNotSingle` | `DecodeOne` got an id that holds several numbers. |
| `ErrNoNumbers`, `ErrInvalidHex` | Nothing to encode, or non-hexadecimal input. |

Decoding re-encodes the result and compares it, so only the canonical spelling of an id is accepted.

The salt and the alphabet are never part of an error message, and `ConnectionConfig`, `Hashids` and `Connection` print
without them (`%v`, `%+v`, `%#v`).

## Testing

```shell
go test -race ./...
```

The tests need no network. `FuzzRoundTrip` fuzzes encode/decode.

## Support and custom work

This package is built and maintained by [Özkan Özcan](https://ozkanozcan.com). See it running in the
[live demo](https://godemo.ozkanozcan.com).

Need a fix sooner, a custom feature, a port of another Laravel package, or a project moved to Laravel Go?
[Hire me](https://ozkanozcan.com/laravel-rust/?utm_source=github&utm_medium=readme&utm_campaign=ozsuite-go-hashids): I reply within one working day.

## License

MIT.
