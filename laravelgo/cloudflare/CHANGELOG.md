# Changelog

## v0.1.0

Unreleased. The Laravel Go adapter of the `cloudflare` core module, counterpart of `monicahq/laravel-cloudflare`.

### Added
- `cloudflare.New()` package with the `LARAVEL_CLOUDFLARE_*` settings, the `Service` (`From`, `GetProxies`, `Reload`, `Cached`, `Ranges`) and the application cache.
- Commands `cloudflare:reload` and `cloudflare:view`.
- Global `Middleware` (installed by `LARAVEL_CLOUDFLARE_REPLACE_IP`), `IP`, `BehindCloudflare` and `RealIP`.
- Kernel trusted proxies from the bundled ranges plus `LARAVEL_CLOUDFLARE_PROXIES` (`LARAVEL_CLOUDFLARE_TRUST_PROXIES`).
- Optional daily reload (`LARAVEL_CLOUDFLARE_SCHEDULE`) and `Config.GetProxies`, the counterpart of `LaravelCloudflare::getProxiesUsing`.
