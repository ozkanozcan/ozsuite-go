# Changelog

## v0.1.0 - Initial release

- Laravel Go package: `geoip.New()`, settings from `GEOIP_*` and provider variables (same names as the
  `laravel-geoip` Rust crate), `From(ctx)` service, `Locate(r)` and `TryLocate(r)` for the client of a request.
- Lookups are cached in the application cache (`CACHE_STORE`) unless `GEOIP_CACHE=false`.
- `geoip:update` command to download the MaxMind GeoLite2 database.
- Optional `GEOIP_TRUST_CLOUDFLARE` to answer from Cloudflare visitor location headers.
