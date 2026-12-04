// Package geocoder geocodes and reverse geocodes: an address, a place name or
// an IP address to coordinates, and coordinates to an address, through Google
// Maps, Nominatim (OpenStreetMap), Mapbox, OpenCage, HERE, Bing Maps and
// GeoPlugin, with a provider Chain, caching, a result limit, locales and
// GeoJSON, WKT, WKB, GPX and KML dumpers.
//
// It is the framework-independent core of the Laravel Go counterpart of the
// PHP package toin0u/geocoder-laravel (GeocoderLaravel) and the library
// willdurand/geocoder it wraps. It is a community package, not an official
// Laravel package. API keys never appear in errors, logs or String output.
//
//	g, _ := geocoder.New(geocoder.Config{
//		Providers: []geocoder.Provider{nominatim},
//		Cache:     geocoder.NewMemoryCache(0),
//	})
//	results, err := g.Geocode(ctx, "Anitkabir, Ankara")
//	if best, ok := results.First(); ok {
//		fmt.Println(best.Coordinates.Latitude, best.Coordinates.Longitude)
//	}
package geocoder
