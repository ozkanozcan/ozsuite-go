# geoip

IP geolocation for Go: country, city, coordinates, time zone and currency for an IP address, from a local
MaxMind GeoLite2 database or from web services, with a fallback chain, caching and a default location for local
addresses. Part of OzSuite for Go. It is the Go counterpart of the `laravel-geoip` Rust crate and of the PHP packages
[`torann/geoip`](https://github.com/Torann/laravel-geoip) and [`stevebauman/location`](https://github.com/stevebauman/location).
The core needs no framework.

The database is read by MaxMind's [`github.com/oschwald/geoip2-golang/v2`](https://github.com/oschwald/geoip2-golang)
(ISC license). This module adds the PHP-package-like API on top: drivers, a fallback chain, caching, a default
location, private address handling and the database updater. For Laravel Go use the adapter module, see
[laravelgo/geoip](../laravelgo/geoip). This is a community package, not an official Laravel package.

**Laravel Go compatibility:** the adapter module [laravelgo/geoip](../laravelgo/geoip) requires Laravel Go v0.3.0
since v0.1.1.

## Install

```shell
go get github.com/ozkanozcan/ozsuite-go/geoip
```

Requires Go 1.26 or newer (the dependency needs it).

## Usage

```go
db, err := geoip.NewMaxMindDatabase(geoip.MaxMindDatabaseConfig{Path: "GeoLite2-City.mmdb", Locale: "en"})
if err != nil {
	return err // wraps geoip.ErrInvalidConfig
}
info, _ := geoip.NewIPInfo(geoip.IPInfoConfig{Token: os.Getenv("IPINFO_TOKEN")})

client, err := geoip.New(geoip.Config{
	Drivers: []geoip.Driver{db, info},      // the database first, ipinfo.io when it does not know the address
	Cache:   geoip.NewMemoryCache(10_000),  // optional, 24 hours by default (Config.CacheTTL)
})

loc, err := client.Locate(ctx, "81.2.69.142")
fmt.Println(loc.City, loc.Country, loc.ISOCode, loc.Lat, loc.Lon, loc.Timezone, loc.Currency)
fmt.Println(loc) // "London, England, United Kingdom"
```

`Location` has `IP`, `ISOCode`, `Country`, `City`, `State`, `StateName`, `PostalCode`, `Lat`, `Lon`, `Timezone`,
`Continent`, `Currency`, `Default` and `Driver`, plus `HasCoordinates()`, `IsKnown()`, `String()` and `ToMap()`
(the `toArray()` of the PHP package). It round-trips through JSON with snake_case keys. Empty strings and `(0, 0)`
mean "unknown".

| Method | What it does |
| --- | --- |
| `Locate(ctx, "1.2.3.4")` / `LocateAddr(ctx, netip.Addr)` | Lookup with an error. |
| `LocateOrDefault(ctx, ip)` / `LocateAddrOrDefault(ctx, addr)` | Never fails: a bad address, a failed chain or an unknown address resolve to the default location. |
| `DefaultLocation()`, `DriverNames()` | Introspection. |

Private, loopback, link-local, carrier-grade NAT, documentation, multicast and other reserved addresses
(`geoip.IsPublic` tells you which) resolve to the default location without touching any driver or the cache. The
default is New Haven, Connecticut like in `torann/geoip`; set your own with `Config.Default`. IPv4-mapped IPv6
addresses are unmapped first.

### Drivers

| Driver | Constructor | Notes |
| --- | --- | --- |
| `maxmind_database` | `NewMaxMindDatabase(MaxMindDatabaseConfig)` | GeoLite2 / GeoIP2 City `.mmdb`. Opened on first use and reloaded when the file changes. Locales: `en`, `de`, `es`, `fr`, `ja`, `pt-BR`, `ru`, `zh-CN`. |
| `maxmind_api` | `NewMaxMindAPI(MaxMindAPIConfig, ...HTTPOption)` | MaxMind web service, HTTP Basic auth (account ID and license key). |
| `ipinfo` | `NewIPInfo(IPInfoConfig, ...HTTPOption)` | ipinfo.io, bearer token. Sends no country name. |
| `ip_api` | `NewIPAPI(IPAPIConfig, ...HTTPOption)` | ip-api.com. Free plan is HTTP only and not for commercial use; paid plans use `https://pro.ip-api.com/json` with a key. |
| `ipdata` | `NewIPData(IPDataConfig, ...HTTPOption)` | ipdata.co, key required. |
| `ipgeolocation` | `NewIPGeolocation(IPGeolocationConfig, ...HTTPOption)` | ipgeolocation.io, key required. |

Web service drivers take `WithHTTPClient(*http.Client)`, `WithBaseURL(string)` (proxies, tests), `WithTimeout` and
`WithConnectTimeout` (5 and 3 seconds by default). Keys are sent in the `Authorization` header where the service allows
it (MaxMind, ipinfo.io) and as the documented query parameter otherwise (ip-api, ipdata, ipgeolocation); transport
errors never include the request URL, so a key does not end up in your logs.

Implement `geoip.Driver` (`Name() string` and `Locate(ctx, netip.Addr) (Location, error)`) for another source. A
driver that does not know an address returns an error wrapping `geoip.ErrNotFound`, and the client moves on to
the next one.

### Cloudflare headers

```go
if loc, ok := geoip.LocationFromCloudflare(r.Header, clientIP); ok {
	// country, city, region, postal code, coordinates, time zone, continent from the CF-* headers
}
```

Only trust these headers when every request really passes through Cloudflare; any client can send them.

### Updating the database

```go
updater, err := geoip.NewUpdater(geoip.UpdaterConfig{
	AccountID: os.Getenv("MAXMIND_ACCOUNT_ID"), LicenseKey: os.Getenv("MAXMIND_LICENSE_KEY"),
	Edition: "GeoLite2-City", Target: "GeoLite2-City.mmdb",
})
report, err := updater.Update(ctx) // report.Path, report.Bytes
```

It downloads `{url}/{edition}/download?suffix=tar.gz` with Basic auth, unpacks the `.mmdb`, opens it with the MaxMind
reader to check it is valid and only then renames it over the old file, so a failed download never breaks a
working database. A `MaxMindDatabase` driver reading that file picks the new one up on its next lookup. The GeoLite2
databases are published on Tuesdays and Fridays.

### Cache

`Cache` is a two method interface (`Get`, `Set` with a TTL). `NewMemoryCache(maxEntries)` is a bounded in-process
implementation; the Laravel Go adapter plugs in the application cache. Cache misses and failures never fail a lookup.

## Errors

Every method that talks to the network takes a `context.Context` first, and a canceled context stops the chain at once.

- Local errors are sentinels for `errors.Is`: `ErrInvalidConfig`, `ErrInvalidIP`, `ErrNotFound`, `ErrDatabase`,
  `ErrUpdate`. They report `Permanent() == true`.
- A web service refusing a request is `*APIError` with `Driver`, `StatusCode`, `Code` and `Message`, and `Permanent()`
  (false for 5xx, 408, 429 and 402). `errors.Is(err, geoip.ErrAuth)` matches 401 and 403,
  `errors.Is(err, geoip.ErrRateLimited)` matches 429 and 402.
- When every driver of a chain failed, the error wraps one `*DriverError` per driver (use `errors.As`); when they
  all answered "unknown" it wraps `ErrNotFound`.

## Coverage

What of `torann/geoip` and `stevebauman/location` this module covers:

| Feature | Status |
| --- | --- |
| Location object (ip, ISO code, country, city, state, postal code, lat/lon, time zone, continent, currency, default) | Supported. Field names follow `torann/geoip`; the `countryName`/`regionName` style names of `stevebauman/location` are not provided. |
| MaxMind local database | Supported (City; a Country database should work but is untested here). |
| MaxMind web service | Supported. |
| ip-api.com (free and pro URL) | Supported. |
| ipinfo.io | Supported. |
| ipdata.co | Supported. |
| ipgeolocation.io | Supported. |
| Cloudflare headers | Supported as a helper (`LocationFromCloudflare`), opt in. |
| Fallback chain of drivers | Supported. |
| Default location, private address handling | Supported. |
| Caching with TTL | Supported (any `Cache`). Cache tags are not. |
| Database download command | Supported as `Updater` (the Laravel Go adapter adds `geoip:update`). |
| ipfinder, GeoPlugin, Kloudend, IP2Location.io | Not supported. |
| MaxMind ISP, ASN, Enterprise, anonymous IP databases | Not supported. |
| Cache clearing command (`geoip:clear`) | Not supported. |
| Distance helper, `geoip()` global helper, facade | Not supported. Idiomatic Go replacements: `Client` methods and the adapter's `From(ctx)` and `Locate(r)`. |
| `localhost_testing` style IP override | Not supported. Use `Config.Default` or a fake `Driver` in tests. |

Deviations from the Rust crate: the Go `Location` uses plain strings and floats instead of options (`(0, 0)` and empty
strings mean unknown); drivers return `ErrNotFound` instead of `None`; ipdata, ipgeolocation and Cloudflare headers are
extra; the database is loaded into memory instead of memory-mapped, so replacing it can never invalidate a lookup in
progress; an unknown locale is a configuration error instead of silently falling back to English.

## Testing

```shell
go test ./...
```

Tests use `httptest` servers for the web services and a small MaxMind fixture database,
`testdata/GeoIP2-City-Test.mmdb`, from [MaxMind-DB](https://github.com/maxmind/MaxMind-DB) (Apache-2.0 or MIT, see
`testdata/README.md`). They never contact a real service. The request shapes of ipdata.co and ipgeolocation.io follow
their public documentation and were verified only against fake servers.

## Credits and license

Place data comes from the MaxMind GeoLite2 databases, which you download yourself under MaxMind's license. If you use
GeoLite2 data, MaxMind asks for this notice: "This product includes GeoLite2 Data created by MaxMind, available from
https://www.maxmind.com." The reader library is `github.com/oschwald/geoip2-golang/v2` by Gregory J. Oschwald
(ISC license).

MIT. See [LICENSE](LICENSE).

## Support and custom work

This package is built and maintained by [Özkan Özcan](https://ozkanozcan.com). See it running in the
[live demo](https://godemo.ozkanozcan.com).

Need a fix sooner, a custom feature, a port of another Laravel package, or a project moved to Laravel Go?
[Hire me](https://ozkanozcan.com/laravel-rust/?utm_source=github&utm_medium=readme&utm_campaign=ozsuite-go-geoip): I reply within one working day.
