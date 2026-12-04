# geocoder (Laravel Go)

Geocoding and reverse geocoding for [Laravel Go](https://laravel.com/go) applications: an address, a place name or an IP
address to coordinates, and coordinates to an address, through Google Maps, Nominatim (OpenStreetMap), Mapbox, OpenCage,
HERE, Bing Maps and GeoPlugin, with a provider chain, caching in the application cache, a result limit, locales and
GeoJSON, WKT, WKB, GPX and KML dumpers. Part of OzSuite for Go.

Laravel Go counterpart of [`toin0u/geocoder-laravel`](https://github.com/geocoder-php/GeocoderLaravel) (GeocoderLaravel),
by Mike Bronner and Antoine Corcy, which wraps [`willdurand/geocoder`](https://github.com/geocoder-php/Geocoder) by
William Durand; also the Go counterpart of the `laravel-geocoder` Rust crate. A community package, not an official
Laravel package.

This is a thin adapter over the framework-independent core module [geocoder](../../geocoder), which holds the providers,
the chain, the cache logic and the dumpers; it reads the settings from the environment, registers the service, caches in
the application's cache and adds two commands. Types, provider names and errors of the core are re-exported.

## Install

```shell
go get github.com/ozkanozcan/ozsuite-go/laravelgo/geocoder
```

Register the package in `bootstrap/app.go`:

```go
Packages: []laravel.Package{geocoder.New()},
```

## Usage

```go
func where(r *web.Request) *web.Response {
	results, err := geocoder.Geocode(r, "1600 Amphitheatre Parkway, Mountain View, CA")
	if err != nil { /* ... */ }
	if best, ok := results.First(); ok {
		return web.JSON(best.Coordinates)
	}
	return web.Text("not found")
}

// Select a provider, limit, locale, skip the cache (each returns a copy):
g, _ := geocoder.From(ctx).Using("nominatim")
berlin, err := g.WithLimit(1).WithLocale("de").Reverse(ctx, 52.52, 13.405)
fresh, err := geocoder.From(ctx).WithoutCache().Geocode(ctx, "Ankara")
geojson, _ := fresh.JSON()
```

`From`, `Geocode` and `Reverse` need a context that carries the application (a request, a job, a command), like
`laravel.ServicesOf`; the cache uses it too.

Commands:

```shell
go run . geocoder:geocode "Anitkabir, Ankara" --provider=nominatim --format=geojson
go run . geocoder:reverse -- 39.925 32.836 --limit=1
```

## Configuration

Settings come from the environment (`.env`):

| Variable | Default | Meaning |
| --- | --- | --- |
| `GEOCODER_PROVIDERS` | `google_maps,geo_plugin` | Providers in the order they are asked: `google_maps`, `nominatim`, `mapbox`, `opencage`, `here`, `bing_maps`, `geo_plugin`. With more than one, a `chain` is the default and each provider stays selectable with `Using`. |
| `GEOCODER_CACHE` | `true` | Cache results in the application cache. |
| `GEOCODER_CACHE_STORE` | default store | Cache store name (`geocoder.cache.store` in the PHP package). An undefined store only turns caching off for that call. |
| `GEOCODER_CACHE_DURATION` | `9999999` | Seconds a result stays cached. |
| `GEOCODER_LIMIT` | `5` | Default result limit. |
| `GEOCODER_LOCALE` | none | Default result language. |
| `GEOCODER_TIMEOUT`, `GEOCODER_CONNECT_TIMEOUT` | `10`, `5` | Seconds. |
| `GOOGLE_MAPS_API_KEY`, `GOOGLE_MAPS_LOCALE` | none, `us` | Google key and region bias (the PHP package's variable names). |
| `NOMINATIM_USER_AGENT` | none | Required for Nominatim, for example `MyApp/1.0 (me@example.com)`. |
| `NOMINATIM_REFERER`, `NOMINATIM_URL` | none, public server | Optional Referer; your own server lifts the public limits. |
| `NOMINATIM_MIN_INTERVAL_MS` | `1000` | Minimum time between Nominatim requests; negative means none. |
| `MAPBOX_ACCESS_TOKEN`, `OPENCAGE_API_KEY`, `HERE_API_KEY`, `BING_MAPS_API_KEY`, `GEOPLUGIN_AUTH_KEY` | none | Provider credentials. |
| `GOOGLE_MAPS_URL`, `MAPBOX_URL`, `OPENCAGE_URL`, `HERE_GEOCODE_URL`, `HERE_REVGEOCODE_URL`, `BING_MAPS_URL`, `GEOPLUGIN_URL` | provider defaults | Endpoint overrides, for proxies and tests. |

`geocoder.New(func(c *geocoder.Config) { ... })` changes the settings before the service is built, and offers
`ExtraProviders`, `Store` (your own cache) and `HTTPClient`. A missing key fails when that provider is asked, so a chain
falls back; an unknown provider name or Nominatim without a user agent stops the application at startup. `Config.String`
redacts every key.

## Coverage

| Feature of the PHP package | Status |
| --- | --- |
| Service provider, config file, container binding | Done (`Package`, `Config`, `From(ctx)`). No package auto-discovery in Laravel Go: add it to `Packages`. |
| `Geocoder` facade | Done as `geocoder.From`, `Geocode` and `Reverse`. |
| geocode, reverse, using, limit, locale, doNotCache, get, toJson, dump | Done (core module). |
| Cache store and duration | Done (`GEOCODER_CACHE_STORE`, `GEOCODER_CACHE_DURATION`). |
| Chain of providers from config | Done (`GEOCODER_PROVIDERS`). |
| Providers: Google Maps, GeoPlugin, Nominatim, Mapbox, OpenCage, HERE, Bing | Done; about 30 other providers are not ported. |
| `adapter` (PSR-18), serializable classes, `reader` (GeoIP2) | Not applicable or not done, see the core README. |
| Commands | Added: `geocoder:geocode`, `geocoder:reverse` (the PHP package has none). |

Estimated coverage of the PHP package including its Laravel integration: about 80 percent.

## License

MIT, see [LICENSE](LICENSE). The API mirrors `toin0u/geocoder-laravel` (MIT, Copyright (c) 2013-2015 Antoine Corcy); its
notice is in [NOTICE](NOTICE).
