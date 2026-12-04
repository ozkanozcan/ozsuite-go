# Changelog

## v0.1.0

First release. Part of OzSuite for Go; the counterpart of the PHP package `toin0u/geocoder-laravel` (GeocoderLaravel) and
of the `laravel-geocoder` Rust crate.

- `Geocoder` service: `Geocode`, `Reverse`, `GeocodeQuery`, `ReverseQuery`, `Using`, `WithLimit`, `WithLocale`,
  `WithoutCache`; immutable and safe for concurrent use.
- Providers: `GoogleMaps`, `Nominatim` (mandatory user agent, one request per second by default), `Mapbox` (Geocoding
  API v6), `OpenCage`, `Here` (Geocoding and Search API v7), `BingMaps` (Enterprise accounts only) and `GeoPlugin`
  (IP addresses). `Provider` interface for custom providers.
- `Chain`: asks providers in order, skips failures, and returns a `*ChainError` when every provider failed.
- Result caching with a pluggable `Cache` (`MemoryCache` included), hash collision check, no caching of empty answers.
- `Results` with `First`, `Dump`, `JSON` and `FeatureCollection`; dumpers `GeoJSON`, `GPX`, `KML`, `WKB` and `WKT`.
- Errors: `ErrInvalidConfig`, `ErrInvalidArgument`, `ErrUnsupported`, `ErrProviderNotFound`, `ErrNoProvider`,
  `ErrInvalidDumper`, and `*APIError` matching `ErrAuth` and `ErrRateLimited`. Keys never appear in errors.
