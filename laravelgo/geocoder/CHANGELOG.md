# Changelog

## v0.1.0

First release (Laravel Go adapter of the `geocoder` core module). Part of OzSuite for Go; the counterpart of the PHP package `toin0u/geocoder-laravel` (GeocoderLaravel) and
of the `laravel-geocoder` Rust crate.

- `geocoder.New()` package: reads the `GEOCODER_*` and per provider settings from the environment, builds the providers
  and the service (a chain plus each provider, selectable with `Using`), registers it and caches in the application's
  cache (default store or `GEOCODER_CACHE_STORE`).
- `From(ctx)`, `Geocode(ctx, text)` and `Reverse(ctx, lat, lon)` helpers (the `Geocoder` facade).
- Commands `geocoder:geocode` and `geocoder:reverse` with `--provider`, `--limit`, `--locale` and `--format`.
- `Config` hooks: `ExtraProviders`, `Store` and `HTTPClient`; `Config.String` redacts every key.
- Types, provider names and errors of the core module are re-exported.
