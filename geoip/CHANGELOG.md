# Changelog

## v0.1.0 - Initial release

- `Client` with an ordered driver chain, a default location for private and reserved addresses, and an
  optional cache (`Cache` interface, bounded in-memory `MemoryCache` with TTL).
- Drivers: local MaxMind GeoLite2 / GeoIP2 database (read with `github.com/oschwald/geoip2-golang/v2`, reloaded when
  the file changes), MaxMind web service, ipinfo.io, ip-api.com, ipdata.co, ipgeolocation.io.
- `LocationFromCloudflare` for Cloudflare visitor location headers.
- `Updater` and `ExtractDatabase` for downloading MaxMind databases atomically.
- Typed errors: `*APIError` (with `Permanent()`), `*DriverError`, sentinels `ErrInvalidConfig`, `ErrInvalidIP`,
  `ErrNotFound`, `ErrDatabase`, `ErrUpdate`, `ErrAuth`, `ErrRateLimited`.
