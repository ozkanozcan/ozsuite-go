# Changelog

## v0.1.0

- `Viewer`: recursive file listing, folders and tree, safe `Resolve`, `Read`, `Clean`, `Delete`, `DeleteAll`, size limit.
- `ParseEntries`: classic Laravel lines, slog text lines and JSON lines (Laravel Go daily channel, Monolog JSON),
  stack traces, `in file:line` suffix, plain fallback for files without headers.
- `Select`: level filter, text search, paging, per-level counts.
- `RenderPage`: self-contained HTML page with escaping, no external assets.
