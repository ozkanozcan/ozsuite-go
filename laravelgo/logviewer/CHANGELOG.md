# Changelog

## v0.1.0

- Laravel Go package: reads `LOGVIEWER_*` settings, builds the core `Viewer`, registers it as a service
  (`logviewer.From(ctx)`).
- Routes under `LOGVIEWER_PATH` (default `/log-viewer`): HTML page, JSON for `Accept: application/json`, download, and
  POST clean, delete and delete-all (CSRF protected, off by default).
- Guarded by `Config.Middleware` and the `Authorize` helper; off outside local and testing unless enabled, and then
  `Register` refuses to start without a middleware (`ErrUnguarded`).
- Reads the Laravel Go daily channel (`LOG_CHANNEL=daily`) in text and JSON format, and PHP Laravel logs.
- `Config.Render` replaces the HTML page.
