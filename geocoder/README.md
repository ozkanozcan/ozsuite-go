# geocoder

Geocoding and reverse geocoding for Go: an address, a place name or an IP address to coordinates, and coordinates to
an address, through Google Maps, Nominatim (OpenStreetMap), Mapbox, OpenCage, HERE, Bing Maps and GeoPlugin, with a
provider chain, caching, a result limit, locales and GeoJSON, WKT, WKB, GPX and KML dumpers. Part of OzSuite for Go.
The core needs no framework and no third-party dependency. For Laravel Go use the adapter module,
[laravelgo/geocoder](../laravelgo/geocoder).

Laravel Go counterpart of [`toin0u/geocoder-laravel`](https://github.com/geocoder-php/GeocoderLaravel) (GeocoderLaravel),
by Mike Bronner and Antoine Corcy, which wraps [`willdurand/geocoder`](https://github.com/geocoder-php/Geocoder) by
William Durand; also the Go counterpart of the `laravel-geocoder` Rust crate. Thank you to the authors and maintainers.
A community package, not an official Laravel package.

**Laravel Go compatibility:** the adapter module [laravelgo/geocoder](../laravelgo/geocoder) requires Laravel Go v0.3.0
since v0.1.1.

## Install

```shell
go get github.com/ozkanozcan/ozsuite-go/geocoder
```

## Usage

```go
nominatim, err := geocoder.NewNominatim(geocoder.NominatimConfig{UserAgent: "MyApp/1.0 (me@example.com)"})
if err != nil { /* ... */ }

g, err := geocoder.New(geocoder.Config{
	Providers: []geocoder.Provider{nominatim},
	Cache:     geocoder.NewMemoryCache(0),
	Limit:     3,
})

results, err := g.Geocode(ctx, "Anitkabir, Ankara")
if best, ok := results.First(); ok {
	fmt.Println(best.Coordinates.Latitude, best.Coordinates.Longitude, best.Locality)
}

berlin, err := g.WithLocale("de").Reverse(ctx, 52.52, 13.405)
geojson, _ := results.JSON()           // first result as a GeoJSON Feature
wkt, _ := results.Dump("wkt")          // one string per result (geojson, gpx, kml, wkb, wkt)
```

`Geocoder` is immutable: `Using`, `WithLimit`, `WithLocale` and `WithoutCache` return a configured copy (the PHP
aggregator is stateful). Queries take provider specific options:

```go
q := geocoder.NewGeocodeQuery("Kings Road").WithLocale("en-GB").WithLimit(3).
	WithBounds(geocoder.Bounds{South: 51.4, West: -0.3, North: 51.6, East: 0}).
	WithData("countrycodes", "gb")
results, err := g.GeocodeQuery(ctx, q)
```

Chain providers with `geocoder.NewChain(nil, google, nominatim)` and register the chain first. A chain skips a failing
provider and returns the first non-empty answer; when every provider failed it returns a `*ChainError` (which still
matches `errors.Is(err, geocoder.ErrAuth)` and friends). Implement `Provider` for your own source and `Cache` for
Redis or a database.

## Providers

| Provider | Name | Official documentation | Notes |
| --- | --- | --- | --- |
| Google Maps | `google_maps` | https://developers.google.com/maps/documentation/geocoding/requests-geocoding , https://developers.google.com/maps/documentation/geocoding/requests-reverse-geocoding | Key required. Query data: `region`, `components`, `result_type` (reverse). |
| Nominatim | `nominatim` | https://nominatim.org/release-docs/latest/api/Search/ , https://nominatim.org/release-docs/latest/api/Reverse/ , https://operations.osmfoundation.org/policies/nominatim/ | User agent required, 1 request per second, cache results. Query data: `countrycodes`, `zoom`. |
| Mapbox | `mapbox` | https://docs.mapbox.com/api/search/geocoding/ | Geocoding API v6. Query data: `country`, `proximity`, `types`. |
| OpenCage | `opencage` | https://opencagedata.com/api | Query data: `countrycode`. |
| HERE | `here` | https://docs.here.com/geocoding-and-search/reference/get_geocode.md , https://docs.here.com/geocoding-and-search/reference/get_revgeocode.md | API key. Country codes are ISO alpha-3. Query data: `countries`. |
| Bing Maps | `bing_maps` | https://learn.microsoft.com/en-us/bingmaps/rest-services/locations/find-a-location-by-query | Retired for free accounts, available to Enterprise accounts until 30 June 2028. |
| GeoPlugin | `geo_plugin` | https://www.geoplugin.com/docs | IP addresses only. Data derived from MaxMind GeoLite requires attribution. |

A provider whose key is missing fails when it is asked (an error wrapping `ErrInvalidConfig`), so a chain can fall back.
Keys never appear in errors: transport errors lose the request URL and `APIError` carries only the status and the
provider's message.

## Dumpers

`GeoJSON` (RFC 7946 Feature, `bbox` for the bounds; `Collection` for a FeatureCollection), `WKT` (`POINT(lon lat)`),
`WKB` (little endian point as hex; `Bytes` for the raw bytes), `GPX` (1.1) and `KML` (2.2). `NewDumper(name)` selects
one by the PHP package's names and returns an `ErrInvalidDumper` error for any other name.

## Coverage of `toin0u/geocoder-laravel`

| Feature of the PHP package | Status |
| --- | --- |
| `geocode`, `reverse`, `geocodeQuery`, `reverseQuery` | Done. |
| `using`, `limit`, `getLimit`, `locale`, `getName`, `getProviders` | Done (immutable copies). |
| `registerProvider(s)` | Done in `Config.Providers`; not on a live instance. |
| `get`, `all`, `toJson` | Done (`Results`). |
| `dump` with geojson, gpx, kml, wkb, wkt and the invalid dumper error | Done. WKB is hex text; GeoJSON uses `bbox`. |
| `doNotCache`, cache store and duration, key hashing, collision guard, no caching of empty results | Done. |
| `Chain` provider | Done (`Chain`); also reports when every provider failed. |
| Providers Google Maps, GeoPlugin, Nominatim, Mapbox, OpenCage, HERE, Bing | Done. About 30 other providers of the PHP ecosystem are not ported. |
| PSR-18 `adapter`, `LaravelHttpClient` | Not applicable: `net/http` (`WithHTTPClient`). |
| `auto_register_serializable_classes` | Not applicable: results are stored as JSON. |
| `reader` and the GeoIP2 / MaxMind binary providers | Not done. See the `geoip` module. |

Laravel integration (config, provider registration, commands, facade) is in the adapter module. Estimated coverage of
the PHP package's features: about 80 percent; the main gap is the number of providers.

## Support and custom work

This package is built and maintained by [Özkan Özcan](https://ozkanozcan.com). See it running in the
[live demo](https://godemo.ozkanozcan.com).

Need a fix sooner, a custom feature, a port of another Laravel package, or a project moved to Laravel Go?
[Hire me](https://ozkanozcan.com/laravel-rust/?utm_source=github&utm_medium=readme&utm_campaign=ozsuite-go-geocoder): I reply within one working day.

## License

MIT, see [LICENSE](LICENSE). The API mirrors `toin0u/geocoder-laravel` (MIT, Copyright (c) 2013-2015 Antoine Corcy); its
notice is in [NOTICE](NOTICE).
