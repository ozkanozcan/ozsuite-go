# laravelgo/cloudflare

Cloudflare's IP ranges, cache reload and the real client IP for [Laravel Go](https://laravel.com/go). A thin adapter
over the framework-independent [cloudflare](../../cloudflare) core module. Part of OzSuite for Go.

Laravel Go counterpart of [monicahq/laravel-cloudflare](https://github.com/monicahq/laravel-cloudflare) (created by
Alexis Saettler and Ogün Karakuş, MIT licensed; its notice is in [NOTICE](NOTICE)).
A community package, not an official Laravel package. Laravel Go is pre-1.0, so its API may change; all framework code
lives in this module.

## Install

```shell
go get github.com/ozkanozcan/ozsuite-go/laravelgo/cloudflare
```

Requires Go 1.27 and Laravel Go v0.1.0 or newer; tested with v0.3.0. List the package in `bootstrap/app.go`:

```go
import (
	laravel "go.laravel.com"

	"github.com/ozkanozcan/ozsuite-go/laravelgo/cloudflare"
)

func Options() laravel.Options {
	return laravel.Options{
		Packages: []laravel.Package{cloudflare.New()},
	}
}
```

`cloudflare.New` accepts functions that change the settings after they are read from the environment, for example
`Config.GetProxies`, the counterpart of `LaravelCloudflare::getProxiesUsing()`:

```go
cloudflare.New(func(cfg *cloudflare.Config) {
	cfg.GetProxies = func(ctx context.Context) ([]string, error) { return []string{"173.245.48.0/20"}, nil }
})
```

## Configuration

Put the settings in `.env` (see [.env.example](.env.example)). The names match the PHP package where it has one, and the
Rust crate. `Register` returns an error, so the application refuses to start, when a setting is invalid.

| Variable | Default | Meaning |
| --- | --- | --- |
| `LARAVEL_CLOUDFLARE_ENABLED` | `true` | `false` turns the middleware and the reload into no-ops (use it in tests). |
| `LARAVEL_CLOUDFLARE_REPLACE_IP` | `false` | Installs the global middleware: `RemoteAddr` becomes `CF-Connecting-IP` for requests from Cloudflare. |
| `LARAVEL_CLOUDFLARE_TRUST_PROXIES` | `false` | Adds the bundled Cloudflare ranges plus `LARAVEL_CLOUDFLARE_PROXIES` to the kernel's trusted proxies. |
| `LARAVEL_CLOUDFLARE_PROXIES` | empty | Extra trusted proxies, comma separated (a load balancer between Cloudflare and the app). |
| `LARAVEL_CLOUDFLARE_CACHE` | `cloudflare.proxies` | Cache key for the ranges. |
| `LARAVEL_CLOUDFLARE_CACHE_TTL` | `2592000` | Seconds the cached ranges stay valid (30 days). The reload renews them. |
| `LARAVEL_CLOUDFLARE_URL` | `https://www.cloudflare.com` | Cloudflare main URL. |
| `LARAVEL_CLOUDFLARE_IPV4_PATH` | `ips-v4` | Path of the IPv4 list. |
| `LARAVEL_CLOUDFLARE_IPV6_PATH` | `ips-v6` | Path of the IPv6 list. |
| `LARAVEL_CLOUDFLARE_TIMEOUT` | `10` | Request timeout in seconds. |
| `LARAVEL_CLOUDFLARE_SCHEDULE` | `false` | Registers `cloudflare:reload` daily in the scheduler. |

## Real client IP

Set `LARAVEL_CLOUDFLARE_REPLACE_IP=true`. The global `cloudflare.Middleware` then:

1. compares the TCP peer with Cloudflare's ranges (from the application cache, loaded and cached on a miss) plus your
   own proxies;
2. for a Cloudflare peer with a valid `CF-Connecting-IP`, stores the address in the request context and makes it the
   request's `RemoteAddr`;
3. for any other peer, **removes** the `CF-Connecting-IP` header, so a visitor cannot forge it. The PHP package believes
   the header from any peer when `replace_ip` is on; this port does not.

Read the visitor with `cloudflare.IP(r)` (the Cloudflare address, or `r.IP()`), and `cloudflare.BehindCloudflare(r)`.
Without `replace_ip`, add the middleware yourself and keep `RemoteAddr`:

```go
Middleware: func(m *laravel.Middleware, cfg *config.Config) {
	m.Global.Append(cloudflare.Middleware{Service: pkg.Service()})
},
```

### Request.IP and the kernel

`Request.IP` is computed by the kernel before any middleware runs, and a middleware cannot change it. To make it the
visitor, set `LARAVEL_CLOUDFLARE_TRUST_PROXIES=true`: the kernel then trusts Cloudflare and follows `X-Forwarded-For`.
That list is the snapshot bundled with the core module (the kernel reads its proxies once, at registration), so a range
Cloudflare adds later shows Cloudflare's address until the module is updated; the middleware above follows the cache
that `cloudflare:reload` refreshes. On Laravel Cloud, where the kernel trusts every proxy, nothing is added.

## Refreshing the cache

```shell
go run . cloudflare:reload
go run . cloudflare:view
```

`cloudflare:reload` downloads both lists, refuses an answer that is not a list of networks, and stores it in the cache.
`cloudflare:view` prints the stored addresses. Set `LARAVEL_CLOUDFLARE_SCHEDULE=true` to run the reload daily, or
schedule it yourself with `s.Command("cloudflare:reload").Daily()`.

If Cloudflare cannot be reached and nothing is cached, the middleware uses the bundled ranges for that request and does
not cache them. `Service` (`cloudflare.From(ctx)`) exposes `GetProxies`, `Reload`, `Cached` and `Ranges`.

## Coverage of monicahq/laravel-cloudflare

| PHP feature | Status |
| --- | --- |
| `CloudflareProxies::load` with `IP_VERSION_4/6/ANY` | done (core `Client.Load`) |
| Config: `enabled`, `replace_ip`, `cache`, `url`, `ipv4-path`, `ipv6-path` | done (`LARAVEL_CLOUDFLARE_*`) |
| `TrustProxies` middleware, Cloudflare ranges as trusted proxies | done (`Middleware`, `LARAVEL_CLOUDFLARE_TRUST_PROXIES`) |
| `replace_ip` with `Cf-Connecting-Ip` | done, stricter: only from Cloudflare peers |
| `$alwaysTrustProxies` merge | done (`LARAVEL_CLOUDFLARE_PROXIES`) |
| Cache with `rememberForever` | done with a 30 day lifetime (renewed by the reload) |
| `cloudflare:reload`, `cloudflare:view` | done |
| `LaravelCloudflare::getProxiesUsing` | done (`Config.GetProxies`) |
| Scheduler suggestion | done, opt in (`LARAVEL_CLOUDFLARE_SCHEDULE`) |
| `CloudflareProxies` facade | not applicable: use `cloudflare.From(ctx)` |
| `vendor:publish` of the config file | not applicable: settings come from the environment |
| Replacing `Request.IP` itself | not possible: the kernel computes it (use `IP(r)` or trusted proxies) |
| Kernel trusted proxies from the live cache | not done: the kernel reads them once at registration |

Estimated coverage: about 85 percent of the PHP package's features, including its Laravel integration.

## Testing

```shell
go test ./...
```

Tests use `httptest` and `laraveltest` and never call Cloudflare. In your own tests set
`LARAVEL_CLOUDFLARE_ENABLED=false`.

## License

MIT. See [LICENSE](LICENSE).
