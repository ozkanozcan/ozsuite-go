# Changelog

## v0.1.0

- `Package` with `New(configure ...func(*Config))` and an idempotent `Register`: reads the `FASTEXCEL_*` settings from
  the environment (csv dialect, escape formulas, auto size, hidden column prefix) and registers the package service. An
  invalid setting stops the application from starting.
- `From(ctx)` returns a new `FastExcel` with the configured defaults; `NewExcel()` ignores the environment.
- `Download` answers with a streamed browser download (xlsx, csv or ods by file name), validating options before any
  byte is sent.
- `ImportUpload` and `ImportUploadSheets` read an uploaded `*web.Upload`, taking the format from the client file name or
  sniffing the content.
- Re-exports of the core module's types, constants, errors and row and source helpers.
