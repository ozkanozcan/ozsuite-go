# Changelog

## v0.1.0

Unreleased. Initial release.

### Added
- `disposableemail.New()` package: reads `DISPOSABLE_EMAIL_*` settings, loads the stored list (else the bundled one) and registers the service and the command.
- `From(ctx)` returns the current `Checker`; a running process picks up lists updated by another process.
- `Indisposable{MX bool}` validation rule.
- `disposable:update` command and `Package.Update` / `Package.Flush`.
- Cache of the list in the application cache (any store, key, TTL) with a cheap version key.
- Scheduler hook: `DISPOSABLE_EMAIL_UPDATE_SCHEDULE` and `ScheduleUpdate`.
- Whitelist, blacklist, subdomain setting, custom `Fetcher`, `HTTPClient` and `MXResolver`.

Requires core `disposableemail` v0.1.0 (the `require` line is raised when the core is tagged).
