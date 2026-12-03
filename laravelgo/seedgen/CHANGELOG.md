# Changelog

## v0.1.0

- Laravel Go package: reads the `ISEED_*` environment variables, registers the `Service`, `From(ctx)` and the `iseed`
  console command with iSeed's options (`--clean`, `--force`, `--database`, `--max`, `--skip`, `--chunksize`,
  `--exclude`, `--orderby`, `--direction`, `--where`, `--classnameprefix`, `--classnamesuffix`, `--prerun`,
  `--postrun`, `--noregister`, `--skip-fk-checks`, `--reset-sequences`, `--blob-format`; `--noindex` and `--dumpauto`
  are accepted).
- Writes `database/seeders/<table>_table_seeder.go` and lists it in the `All` slice of `seeders.go`, creating the file
  and honoring the `// iseed_start` and `// iseed_end` markers.
- Reads rows from the default or a named connection (`ReadTable`, `ListTables`, `FromDatabase`, `ReadOptions`,
  `TableNotFoundError`); binary columns, empty blobs and text returned as bytes keep their type.
- Core types, errors and helpers re-exported from `github.com/ozkanozcan/ozsuite-go/seedgen`.
- Round-trip test: generated seeders are built and run in a separate module and the tables are compared.
