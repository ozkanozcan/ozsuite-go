# Changelog

## v0.1.0

Initial release. The Go counterpart of the `laravel-cloudflare` Rust crate and of `monicahq/laravel-cloudflare`.

### Added
- `Client` (`New`, `Load`, `LoadRanges`, `Endpoint`) downloading Cloudflare's `ips-v4` and `ips-v6` lists with strict validation, `IPVersion` (`IPv4`, `IPv6`, `IPAny`), `Config` with the PHP package's defaults.
- `Ranges` (`ParseRanges`, `ParseRangesText`, `Contains`, `Merge`, `Strings`) and `Bundled`, a snapshot of Cloudflare's ranges as of 2026-12-03.
- `ClientIP`, `PeerAddr`, `Apply`, `Middleware`, `RealIP` and `FromContext`: `CF-Connecting-IP` is believed only from a trusted peer, and removed from every other request.
- Errors `ErrLoad`, `StatusError`, `ErrInvalidRange` and `ErrInvalidConfig`.
