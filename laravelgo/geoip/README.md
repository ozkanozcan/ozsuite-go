# geoip (Laravel Go)

IP geolocation for [Laravel Go](https://laravel.com/go) applications: country, city, coordinates, time zone and
currency for the client of a request or any IP address, from a local MaxMind GeoLite2 database or from MaxMind's web
service, ipinfo.io, ip-api.com, ipdata.co and ipgeolocation.io, with fallbacks, caching and a default location for
local addresses. Part of OzSuite for Go. It is the Laravel Go counterpart of the PHP packages
[`torann/geoip`](https://github.com/Torann/laravel-geoip) and
[`stevebauman/location`](https://github.com/stevebauman/location), and of the `laravel-geoip` Rust crate.

This is a thin adapter over the framework-independent core module [geoip](../../geoip), which does the lookups with
MaxMind's [`github.com/oschwald/geoip2-golang/v2`](https://github.com/oschwald/geoip2-golang) (ISC license). What this
package adds is the PHP-package-like API and the Laravel Go integration: settings from `.env`, a service, the client
IP of a request (with the framework's trusted proxy handling), the application cache and the `geoip:update` command.
It is a community package, not an official Laravel package.

## Install

```shell
go get github.com/ozkanozcan/ozsuite-go/laravelgo/geoip
```

Requires Go 1.27 (like Laravel Go). Add the package in `bootstrap/app.go`:

```go
import "github.com/ozkanozcan/ozsuite-go/laravelgo/geoip"

laravel.Options{
	Packages: []laravel.Package{geoip.New()},
}
```

Then download the free GeoLite2 database (create a MaxMind account and a license key first):

```shell
laravel geoip:update
laravel geoip:update --edition=GeoLite2-Country --path=storage/app/geoip/country.mmdb
```

Schedule it weekly with the framework scheduler; MaxMind publishes updates on Tuesdays and Fridays. A running
application notices the new file on its next lookup. A missing database does not stop the application from starting.

## Configuration

Settings are read from the environment. Copy [.env.example](.env.example) into your `.env`. The variable names are
the same as in the Rust crate.

| Variable | Default | Meaning |
| --- | --- | --- |
| `GEOIP_DRIVER` | `maxmind_database` | Primary driver: `maxmind_database`, `maxmind_api`, `ipinfo`, `ip_api`, `ipdata` or `ipgeolocation`. |
| `GEOIP_FALLBACK` | none | Comma separated drivers tried when the primary one fails or does not know the address. |
| `GEOIP_DATABASE_PATH` | `storage/app/geoip/GeoLite2-City.mmdb` | The `.mmdb` file. |
| `GEOIP_DATABASE_EDITION` | `GeoLite2-City` | Edition downloaded by `geoip:update`. |
| `MAXMIND_ACCOUNT_ID` / `MAXMIND_LICENSE_KEY` | none | MaxMind credentials (web service and download). |
| `MAXMIND_API_URL` | `https://geolite.info/geoip/v2.1/city` | Use `https://geoip.maxmind.com/geoip/v2.1/city` for the paid service. |
| `MAXMIND_DOWNLOAD_URL` | `https://download.maxmind.com/geoip/databases` | Database download base URL. |
| `IPINFO_TOKEN` / `IPINFO_URL` | none / `https://ipinfo.io` | ipinfo.io. |
| `IPAPI_KEY` / `IPAPI_URL` | none / `http://ip-api.com/json` | ip-api.com. The free plan is HTTP only and not for commercial use. |
| `IPDATA_KEY` / `IPDATA_URL` | none / `https://api.ipdata.co` | ipdata.co (key required). |
| `IPGEOLOCATION_KEY` / `IPGEOLOCATION_URL` | none / `https://api.ipgeolocation.io/ipgeo` | ipgeolocation.io (key required). |
| `GEOIP_LOCALE` | `en` | Place names: `en`, `de`, `es`, `fr`, `ja`, `pt-BR`, `ru`, `zh-CN`. |
| `GEOIP_CACHE` | `true` | Cache lookups in the application cache (the store `CACHE_STORE` selects). |
| `GEOIP_CACHE_TTL` | `86400` | Cache lifetime in seconds. |
| `GEOIP_TIMEOUT` / `GEOIP_CONNECT_TIMEOUT` | `5` / `3` | Web service timeouts in seconds. |
| `GEOIP_TRUST_CLOUDFLARE` | `false` | Answer from Cloudflare's visitor location headers when present (see below). Not in the Rust crate. |
| `GEOIP_DEFAULT_*` | New Haven, CT, US | `ISO_CODE`, `COUNTRY`, `CITY`, `STATE`, `STATE_NAME`, `POSTAL_CODE`, `LAT`, `LON`, `TIMEZONE`, `CONTINENT`, `CURRENCY` of the default location. |

`Register` fails, and the application does not start, for an unknown driver, a missing key (the error names the
variable to set), an unsupported locale or a bad URL. Secrets are redacted from `Config` output (`fmt`, `%+v`, `%#v`),
never put in error messages, and keys travel in the `Authorization` header where the service allows it.

To change settings in code, or to add your own driver, pass functions to `geoip.New`:

```go
geoip.New(func(c *geoip.Config) {
	c.Fallback = []string{"ipinfo"}
	c.Drivers = append(c.Drivers, myDriver) // tried after the configured ones
	c.Default.City = "Ankara"
	// c.Store = myRedisCache                // replaces the application cache
})
```

## Using it

```go
func welcome(r *web.Request) *web.Response {
	loc := geoip.Locate(r)

	return web.Text(fmt.Sprintf("Hello from %s (%s, %s)", loc.City, loc.Country, loc.Timezone))
}
```

| Function | What it does |
| --- | --- |
| `geoip.Locate(r)` | The location of the request's client. Never fails: private and local clients, an unusable address and failed lookups give the default location (`loc.Default` is true). |
| `geoip.TryLocate(r)` | The same, but returns the error of a failed lookup. |
| `geoip.ClientIP(r)` | The client address as a `netip.Addr`. |
| `geoip.From(ctx)` | The core `*geoip.Client`: `Locate`, `LocateAddr`, `LocateOrDefault`, `DefaultLocation`, `DriverNames`. |

```go
loc, err := geoip.From(ctx).Locate(ctx, "81.2.69.142") // any context that carries the application
```

The client address is `r.IP()`, so it follows the framework's trusted proxy handling: `X-Forwarded-For` counts only
when the request came through a proxy listed in `m.Proxies` of your middleware options (or on Laravel Cloud). Behind a
load balancer, trust it there, otherwise every visitor looks like the load balancer and gets the default location.

`Location` has `IP`, `ISOCode`, `Country`, `City`, `State`, `StateName`, `PostalCode`, `Lat`, `Lon`, `Timezone`,
`Continent`, `Currency`, `Default` and `Driver`, and JSON keys in snake_case, so `web.JSON(loc)` works. The core README
describes the type and the drivers in full.

### Caching

Lookups are stored in the application's default cache for `GEOIP_CACHE_TTL` seconds, so they follow `CACHE_STORE`
(`memory`, `database`, `redis`, `failover`). Cache failures are logged and never fail a lookup. The cache needs a
context that carries the application, as requests, jobs and commands do; any other context simply skips the cache. Set
`GEOIP_CACHE=false` to turn caching off.

### Cloudflare

With `GEOIP_TRUST_CLOUDFLARE=true`, `Locate` and `TryLocate` answer from the `CF-IPCountry`, `CF-IPCity`, `CF-Region`,
`CF-Region-Code`, `CF-Postal-Code`, `CF-IPLatitude`, `CF-IPLongitude`, `CF-Timezone` and `CF-IPContinent` headers when
they are present and fall back to the driver chain otherwise. Enable "Add visitor location headers" in the Cloudflare
dashboard for everything but the country. Only turn this on when every request really comes through Cloudflare and your
origin refuses direct connections: any client can send these headers, and a visitor could choose their own location.

## Errors

Match with `errors.Is`: `geoip.ErrInvalidConfig`, `ErrInvalidIP`, `ErrNotFound`, `ErrDatabase`, `ErrUpdate`, and the
category sentinels `ErrAuth` and `ErrRateLimited` for web service refusals. A refused request is a `*geoip.APIError`
(`Driver`, `StatusCode`, `Code`, `Message`, `Permanent()`); a chain of failing drivers wraps one `*geoip.DriverError`
each. `geoip.ErrNotRegistered` means the package is not installed.

## Coverage

What of `torann/geoip` and `stevebauman/location` this package covers:

| Feature | Status |
| --- | --- |
| Location object (ip, ISO code, country, city, state, postal code, lat/lon, time zone, continent, currency, default) | Supported. Field names follow `torann/geoip`. |
| MaxMind local database, MaxMind web service | Supported. |
| ip-api.com, ipinfo.io, ipdata.co, ipgeolocation.io | Supported. |
| Cloudflare headers | Supported, opt in with `GEOIP_TRUST_CLOUDFLARE`. |
| Fallback chain, default location, private address handling | Supported. |
| Client IP of the request with trusted proxy handling | Supported through `r.IP()`. |
| Caching | Supported in the application cache. Cache tags are not. |
| `geoip:update` | Supported. It is not scheduled for you. |
| `geoip:clear` command | Not supported. |
| ipfinder, GeoPlugin, Kloudend, IP2Location.io drivers | Not supported. |
| MaxMind ISP, ASN, Enterprise, anonymous IP databases | Not supported. |
| Facade or global `geoip()` helper | Not supported. Use `geoip.From(ctx)` and `geoip.Locate(r)`. |
| Middleware, template functions, validation rules | Not supported. |
| `localhost_testing` IP override | Not supported. Use `laraveltest`'s `WithIP`, or `Config.Default`. |

## Testing

```shell
go test ./...
```

Tests run the package through `laraveltest` with `httptest` fake web services, a fake download server for
`geoip:update` and a small MaxMind fixture database from [MaxMind-DB](https://github.com/maxmind/MaxMind-DB)
(Apache-2.0 or MIT, see `testdata/README.md`). They never contact a real service. In your own tests, point the `*_URL`
variables at an `httptest` server, add a fake `geoip.Driver` through `Config.Drivers`, or send requests with
`client.WithIP("2.125.160.216")`.

## Credits and license

Place data comes from the MaxMind GeoLite2 databases, which you download yourself under MaxMind's license. If you use
GeoLite2 data, MaxMind asks for this notice: "This product includes GeoLite2 Data created by MaxMind, available from
https://www.maxmind.com." The reader library is `github.com/oschwald/geoip2-golang/v2` by Gregory J. Oschwald
(ISC license).

MIT. See [LICENSE](LICENSE).
