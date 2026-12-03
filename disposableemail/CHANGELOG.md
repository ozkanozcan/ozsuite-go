# Changelog

## v0.1.0

Unreleased. Initial release.

### Added
- `Checker` with `IsDisposable`, `IsNotDisposable`, `IsIndisposable` and `Check` (optional MX inspection), safe for concurrent use. Matching is exact on the email's domain, or on label boundaries with `WithIncludeSubdomains`.
- `WithWhitelist`, `WithBlacklist`, `WithMXResolver` options. A whitelisted domain always passes.
- A bundled snapshot of the public disposable/disposable-email-domains list (`Embedded`, `NewDefault`), about 109,000 domains.
- `HTTPFetcher`, `Fetcher`, `FetcherFunc` and `FetchAll` to fetch and merge sources (http and https only, size limit, strict JSON array check, no credentials in errors).
- `SaveFile`, `LoadFile`, `RemoveFile` and `Load` (stored list first, then the bundled one). Writes are atomic and an empty list is refused.
