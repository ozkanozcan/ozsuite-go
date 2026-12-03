# Changelog

## v0.1.0

- `Generate` writes a gofmt'd Laravel Go seeder from a `Table`: delete, then chunked inserts of `db.Values`, with typed
  literals for nil, bool, integers, floats, strings, `[]byte`, `time.Time`, pointers, named basic types and
  `driver.Valuer` values.
- `Options`: package, class name prefix and suffix, connection, chunk size, pre and post run events, foreign key and
  PostgreSQL sequence options, binary format (`BlobHex`, `BlobBase64`, `BlobEscaped`) and a custom stub with
  placeholders (`DefaultStub`, `Placeholders`).
- `SeederName` and `FuncName`.
- `NewSeedersFile`, `AddSeeder` and `CleanSection` edit a `seeders.go` file and honor the `// iseed_start` and
  `// iseed_end` markers.
- Sentinel errors for `errors.Is`.
