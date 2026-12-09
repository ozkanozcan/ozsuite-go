# cloudflare

Cloudflare's IP ranges and the real client IP behind Cloudflare, for Go. Standard library only, no framework needed.
Part of OzSuite for Go. It is the Go counterpart of the `laravel-cloudflare` Rust crate and of the PHP package
[monicahq/laravel-cloudflare](https://github.com/monicahq/laravel-cloudflare) (created by Alexis Saettler and Ogün
Karakuş, MIT licensed; its notice is in [NOTICE](NOTICE)).

For Laravel Go (cache, commands, middleware, scheduler) use the adapter module, see
[laravelgo/cloudflare](../laravelgo/cloudflare). This is a community package, not an official Laravel package.

**Laravel Go compatibility:** the adapter module [laravelgo/cloudflare](../laravelgo/cloudflare) requires Laravel Go v0.3.0
since v0.1.1.

## Install

```shell
go get github.com/ozkanozcan/ozsuite-go/cloudflare
```

Requires Go 1.24 or newer.

## Usage

```go
client, err := cloudflare.New(cloudflare.DefaultConfig())
if err != nil {
	return err // wraps cloudflare.ErrInvalidConfig
}

// Both lists as address/prefix lines, IPv4 first (CloudflareProxies::load).
lines, err := client.Load(ctx, cloudflare.IPAny)
// Or parsed.
ranges, err := client.LoadRanges(ctx, cloudflare.IPAny)
```

Believe `CF-Connecting-IP` only from a connection that really comes from Cloudflare:

```go
peer, _ := cloudflare.PeerAddr(r.RemoteAddr)
if client, ok := cloudflare.ClientIP(peer, r.Header.Get(cloudflare.ConnectingIPHeader), ranges); ok {
	// client is the visitor
}
```

Or use the standard `net/http` middleware. It stores the address in the context (`cloudflare.RealIP(r)`), optionally
replaces `RemoteAddr` (the PHP `replace_ip`), and removes the header from every other peer so it cannot be forged
(the PHP package believes the header from any peer):

```go
mux := cloudflare.Middleware(func(ctx context.Context) cloudflare.Ranges { return cached }, true)(handler)
```

A nil range function trusts the ranges bundled with this release (`cloudflare.Bundled()`), a snapshot of
<https://www.cloudflare.com/ips-v4> and `ips-v6` as of 2026-12-03. Use `ParseRanges("10.0.0.0/8")` and `Merge` to
add a load balancer of your own.

Parsing is strict: a line that is not an address or CIDR range is an error (`ErrInvalidRange`, wrapped in `ErrLoad`),
so a broken answer never silently shrinks the trusted set. Every load failure wraps `ErrLoad`; a non-2xx answer is a
`*StatusError`.

## Coverage of monicahq/laravel-cloudflare

| PHP feature | Status |
| --- | --- |
| `CloudflareProxies::load` with `IP_VERSION_4/6/ANY` | done (`Client.Load`, `IPVersion`) |
| Configurable url, `ipv4-path`, `ipv6-path` | done (`Config`) |
| Cloudflare ranges as trusted proxies, `replace_ip` with `Cf-Connecting-Ip` | done (`Apply`, `Middleware`), stricter: only from Cloudflare peers |
| Cache, `cloudflare:reload`, `cloudflare:view`, scheduler | in the Laravel Go adapter |
| `getProxiesUsing` | in the adapter (`Config.GetProxies`) |

The core covers the framework-independent half; the adapter has the rest. Together about 90 percent of the PHP
package. Reference: <https://developers.cloudflare.com/fundamentals/concepts/cloudflare-ip-addresses/> and
<https://developers.cloudflare.com/fundamentals/reference/http-headers/#cf-connecting-ip>.

## Testing

```shell
go test ./...
```

Tests use `httptest` and never call Cloudflare.

## Support and custom work

This package is built and maintained by [Özkan Özcan](https://ozkanozcan.com). See it running in the
[live demo](https://godemo.ozkanozcan.com).

Need a fix sooner, a custom feature, a port of another Laravel package, or a project moved to Laravel Go?
[Hire me](https://ozkanozcan.com/laravel-rust/?utm_source=github&utm_medium=readme&utm_campaign=ozsuite-go-cloudflare): I reply within one working day.

## License

MIT. See [LICENSE](LICENSE).
