# Changelog

## v0.1.0

Initial release.

- `logfake.Use(fake)`, a `laraveltest` option that replaces the test application's logger with the fake, wrapped with
  `web.LogHandler` so lines carry the request id and the `log.With` values.
- `logfake.Install(fake)`, a Laravel Go package that replaces the logger handler through `Registrar.LogHandler` and
  names the default channel after the first `LOG_CHANNEL` entry.
- `logfake.Logger(fake)` for `laravel.Options.Logger`, and `logfake.SetDefault(fake)` for `slog`'s default logger.
- Types, levels and `New` re-exported from `github.com/ozkanozcan/ozsuite-go/logfake`.
