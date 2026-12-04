package geocoder_test

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/ozkanozcan/ozsuite-go/geocoder"
)

const key = "super-secret-key-123"

const googleBody = `{"status":"OK","results":[{"address_components":[
{"long_name":"1600","short_name":"1600","types":["street_number"]},
{"long_name":"Amphitheatre Parkway","short_name":"Amphitheatre Pkwy","types":["route"]},
{"long_name":"Mountain View","short_name":"Mountain View","types":["locality","political"]},
{"long_name":"Santa Clara County","short_name":"Santa Clara County","types":["administrative_area_level_2","political"]},
{"long_name":"California","short_name":"CA","types":["administrative_area_level_1","political"]},
{"long_name":"United States","short_name":"US","types":["country","political"]},
{"long_name":"94043","short_name":"94043","types":["postal_code"]}],
"formatted_address":"1600 Amphitheatre Pkwy, Mountain View, CA 94043, USA",
"geometry":{"location":{"lat":37.4224764,"lng":-122.0842499},"viewport":{"northeast":{"lat":37.4238,"lng":-122.0829},"southwest":{"lat":37.4211,"lng":-122.0856}}},
"place_id":"ChIJ2eUgeAK6j4ARbn5u_wAGqWA"}]}`

func TestGoogleMapsGeocodesAndMapsComponents(t *testing.T) {
	srv := newFake(t, jsonBody(googleBody))
	p := must(geocoder.NewGoogleMaps(geocoder.GoogleMapsConfig{APIKey: key, Region: "us", URL: srv.URL}))

	res, err := p.Geocode(context.Background(), geocoder.NewGeocodeQuery("1600 Amphitheatre Parkway").WithLocale("tr"))
	if err != nil {
		t.Fatal(err)
	}
	q, _, path := srv.last()
	if path != "/maps/api/geocode/json" || q.Get("address") != "1600 Amphitheatre Parkway" || q.Get("key") != key || q.Get("language") != "tr" || q.Get("region") != "us" {
		t.Errorf("request = %s %v", path, q)
	}
	a := res[0]
	if a.ProvidedBy != "google_maps" || a.StreetNumber != "1600" || a.StreetName != "Amphitheatre Parkway" || a.Locality != "Mountain View" ||
		a.PostalCode != "94043" || a.Country != "United States" || a.CountryCode != "US" || a.ID != "ChIJ2eUgeAK6j4ARbn5u_wAGqWA" {
		t.Errorf("address = %+v", a)
	}
	if l, _ := a.AdminLevel(1); l.Code != "CA" {
		t.Errorf("level 1 = %+v", l)
	}
	if l, _ := a.AdminLevel(2); l.Name != "Santa Clara County" {
		t.Errorf("level 2 = %+v", l)
	}
	if lat, _ := a.Latitude(); lat != 37.4224764 {
		t.Errorf("lat = %v", lat)
	}
	if a.Bounds == nil || a.Bounds.West != -122.0856 {
		t.Errorf("bounds = %+v", a.Bounds)
	}
}

func TestGoogleMapsReverseAndStatuses(t *testing.T) {
	srv := newFake(t, jsonBody(googleBody))
	p := must(geocoder.NewGoogleMaps(geocoder.GoogleMapsConfig{APIKey: key, URL: srv.URL}))
	rq := must(geocoder.NewReverseQuery(37.42, -122.08)).WithData("result_type", "street_address")
	if res, err := p.Reverse(context.Background(), rq); err != nil || len(res) != 1 {
		t.Fatalf("reverse = %v, %v", res, err)
	}
	q, _, _ := srv.last()
	if q.Get("latlng") != "37.42,-122.08" || q.Get("result_type") != "street_address" {
		t.Errorf("query = %v", q)
	}

	for status, check := range map[string]func(error) bool{
		"OVER_QUERY_LIMIT": func(e error) bool { return errors.Is(e, geocoder.ErrRateLimited) },
		"REQUEST_DENIED":   func(e error) bool { return errors.Is(e, geocoder.ErrAuth) },
		"INVALID_REQUEST": func(e error) bool {
			var api *geocoder.APIError

			return errors.As(e, &api) && api.Code == "INVALID_REQUEST"
		},
	} {
		s := newFake(t, jsonBody(`{"status":"`+status+`","results":[],"error_message":"nope"}`))
		p := must(geocoder.NewGoogleMaps(geocoder.GoogleMapsConfig{APIKey: key, URL: s.URL}))
		if _, err := p.Geocode(context.Background(), geocoder.NewGeocodeQuery("x")); !check(err) {
			t.Errorf("%s: err = %v", status, err)
		}
	}
	zero := newFake(t, jsonBody(`{"status":"ZERO_RESULTS","results":[]}`))
	pz := must(geocoder.NewGoogleMaps(geocoder.GoogleMapsConfig{APIKey: key, URL: zero.URL}))
	if res, err := pz.Geocode(context.Background(), geocoder.NewGeocodeQuery("x")); err != nil || len(res) != 0 {
		t.Errorf("zero results = %v, %v", res, err)
	}
}

func TestMissingKeyAndKeyNeverLeaks(t *testing.T) {
	p := must(geocoder.NewGoogleMaps(geocoder.GoogleMapsConfig{URL: "http://127.0.0.1:1"}))
	_, err := p.Geocode(context.Background(), geocoder.NewGeocodeQuery("x"))
	if !errors.Is(err, geocoder.ErrInvalidConfig) || !strings.Contains(err.Error(), "GOOGLE_MAPS_API_KEY") {
		t.Errorf("err = %v", err)
	}

	keyed := must(geocoder.NewGoogleMaps(geocoder.GoogleMapsConfig{APIKey: key, URL: "http://127.0.0.1:1"}))
	_, err = keyed.Geocode(context.Background(), geocoder.NewGeocodeQuery("x"))
	if err == nil || strings.Contains(err.Error(), key) {
		t.Errorf("connection error = %v", err)
	}
	if _, err := keyed.Geocode(context.Background(), geocoder.NewGeocodeQuery("  ")); !errors.Is(err, geocoder.ErrInvalidArgument) {
		t.Errorf("empty text err = %v", err)
	}
}

func TestHTTPStatusesMapToTypedErrors(t *testing.T) {
	status := 401
	srv := newFake(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(status) })
	p := must(geocoder.NewOpenCage(geocoder.OpenCageConfig{APIKey: key, URL: srv.URL}))
	ask := func() error {
		_, err := p.Geocode(context.Background(), geocoder.NewGeocodeQuery("x"))

		return err
	}
	if err := ask(); !errors.Is(err, geocoder.ErrAuth) {
		t.Errorf("401 = %v", err)
	}
	status = 402
	if err := ask(); !errors.Is(err, geocoder.ErrRateLimited) {
		t.Errorf("402 = %v", err)
	}
	status = 429
	err := ask()
	var api *geocoder.APIError
	if !errors.Is(err, geocoder.ErrRateLimited) || !errors.As(err, &api) || api.Permanent() {
		t.Errorf("429 = %v", err)
	}
	status = 500
	if err := ask(); err == nil || errors.Is(err, geocoder.ErrAuth) || !strings.Contains(err.Error(), "HTTP 500") {
		t.Errorf("500 = %v", err)
	}
}

func TestNominatimNeedsAUserAgentAndSendsIt(t *testing.T) {
	if _, err := geocoder.NewNominatim(geocoder.NominatimConfig{UserAgent: "  "}); !errors.Is(err, geocoder.ErrInvalidConfig) {
		t.Errorf("err = %v", err)
	}
	srv := newFake(t, jsonBody(`[{"place_id":1234,"lat":"39.925","lon":"32.836","display_name":"Anitkabir, Ankara",
"boundingbox":["39.92","39.93","32.83","32.84"],
"address":{"road":"Akdeniz Caddesi","suburb":"Cankaya","town":"Ankara","state":"Ankara","postcode":"06570","country":"Turkiye","country_code":"tr","ISO3166-2-lvl4":"TR-06"}}]`))
	p := must(geocoder.NewNominatim(geocoder.NominatimConfig{URL: srv.URL, UserAgent: "MyApp/1.0 (me@example.com)", Referer: "https://example.com", MinInterval: -1}))
	q := geocoder.NewGeocodeQuery("Anitkabir").WithLimit(2).WithLocale("tr").WithData("countrycodes", "TR")
	res, err := p.Geocode(context.Background(), q)
	if err != nil {
		t.Fatal(err)
	}
	vals, hdr, path := srv.last()
	if path != "/search" || vals.Get("q") != "Anitkabir" || vals.Get("format") != "jsonv2" || vals.Get("addressdetails") != "1" ||
		vals.Get("limit") != "2" || vals.Get("accept-language") != "tr" || vals.Get("countrycodes") != "tr" {
		t.Errorf("request = %s %v", path, vals)
	}
	if hdr.Get("User-Agent") != "MyApp/1.0 (me@example.com)" || hdr.Get("Referer") != "https://example.com" {
		t.Errorf("headers = %v", hdr)
	}
	a := res[0]
	if lat, _ := a.Latitude(); lat != 39.925 || a.ID != "1234" || a.StreetName != "Akdeniz Caddesi" || a.SubLocality != "Cankaya" ||
		a.Locality != "Ankara" || a.CountryCode != "TR" {
		t.Errorf("address = %+v", a)
	}
	if l, _ := a.AdminLevel(1); l.Code != "06" {
		t.Errorf("level 1 = %+v", l)
	}
	if b := a.Bounds; b == nil || b.South != 39.92 || b.North != 39.93 || b.West != 32.83 || b.East != 32.84 {
		t.Errorf("bounds = %+v", a.Bounds)
	}
}

func TestNominatimReverseAndUnknownPlace(t *testing.T) {
	srv := newFake(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("lat") == "0" {
			_, _ = w.Write([]byte(`{"error":"Unable to geocode"}`))

			return
		}
		_, _ = w.Write([]byte(`{"place_id":9,"lat":"39.9","lon":"32.8","display_name":"Somewhere","address":{"city":"Ankara","country_code":"tr"}}`))
	})
	p := must(geocoder.NewNominatim(geocoder.NominatimConfig{URL: srv.URL, UserAgent: "App/1", MinInterval: -1}))
	found, err := p.Reverse(context.Background(), must(geocoder.NewReverseQuery(39.9, 32.8)))
	if err != nil || len(found) != 1 || found[0].Locality != "Ankara" {
		t.Errorf("found = %v, %v", found, err)
	}
	missing, err := p.Reverse(context.Background(), must(geocoder.NewReverseQuery(0, 0)))
	if err != nil || len(missing) != 0 {
		t.Errorf("missing = %v, %v", missing, err)
	}
}

func TestNominatimSpacesRequests(t *testing.T) {
	srv := newFake(t, jsonBody(`[]`))
	p := must(geocoder.NewNominatim(geocoder.NominatimConfig{URL: srv.URL, UserAgent: "App/1", MinInterval: 150 * time.Millisecond}))
	start := time.Now()
	for range 3 {
		if _, err := p.Geocode(context.Background(), geocoder.NewGeocodeQuery("x")); err != nil {
			t.Fatal(err)
		}
	}
	if time.Since(start) < 290*time.Millisecond {
		t.Errorf("3 requests took %v", time.Since(start))
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := p.Geocode(ctx, geocoder.NewGeocodeQuery("x")); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled = %v", err)
	}
}

const mapboxBody = `{"type":"FeatureCollection","features":[{"id":"dXJu","type":"Feature",
"geometry":{"type":"Point","coordinates":[-77.0365,38.8977]},
"properties":{"mapbox_id":"dXJu","feature_type":"address","name":"1600 Pennsylvania Avenue NW",
"full_address":"1600 Pennsylvania Avenue NW, Washington, District of Columbia 20500, United States","bbox":[-77.04,38.89,-77.03,38.90],
"context":{"address":{"address_number":"1600","street_name":"Pennsylvania Avenue NW"},"postcode":{"name":"20500"},"place":{"name":"Washington"},
"neighborhood":{"name":"Downtown"},"district":{"name":"District of Columbia County"},"region":{"name":"District of Columbia","region_code":"DC"},
"country":{"name":"United States","country_code":"us"}}}}]}`

func TestMapboxV6(t *testing.T) {
	srv := newFake(t, jsonBody(mapboxBody))
	p := must(geocoder.NewMapbox(geocoder.MapboxConfig{AccessToken: key, URL: srv.URL}))
	res, err := p.Geocode(context.Background(), geocoder.NewGeocodeQuery("1600 Pennsylvania").WithLimit(50).WithData("country", "us"))
	if err != nil {
		t.Fatal(err)
	}
	q, _, path := srv.last()
	if path != "/search/geocode/v6/forward" || q.Get("access_token") != key || q.Get("limit") != "10" || q.Get("country") != "us" || q.Get("q") != "1600 Pennsylvania" {
		t.Errorf("request = %s %v", path, q)
	}
	a := res[0]
	if lat, _ := a.Latitude(); lat != 38.8977 {
		t.Errorf("lat = %v", lat)
	}
	if lon, _ := a.Longitude(); lon != -77.0365 {
		t.Errorf("lon = %v", lon)
	}
	if a.StreetNumber != "1600" || a.StreetName != "Pennsylvania Avenue NW" || a.PostalCode != "20500" || a.Locality != "Washington" ||
		a.SubLocality != "Downtown" || a.CountryCode != "US" {
		t.Errorf("address = %+v", a)
	}
	if l, _ := a.AdminLevel(1); l.Code != "DC" {
		t.Errorf("level 1 = %+v", l)
	}
	if a.Bounds == nil || a.Bounds.West != -77.04 || a.Bounds.North != 38.90 {
		t.Errorf("bounds = %+v", a.Bounds)
	}

	rq := must(geocoder.NewReverseQuery(38.8977, -77.0365)).WithLimit(3)
	if r, err := p.Reverse(context.Background(), rq); err != nil || len(r) != 1 {
		t.Fatalf("reverse = %v, %v", r, err)
	}
	q, _, path = srv.last()
	if path != "/search/geocode/v6/reverse" || q.Get("limit") != "1" || q.Get("longitude") != "-77.0365" || q.Get("latitude") != "38.8977" {
		t.Errorf("reverse request = %s %v", path, q)
	}
}

func TestOpenCage(t *testing.T) {
	srv := newFake(t, jsonBody(`{"status":{"code":200,"message":"OK"},"results":[{"components":{"house_number":"10","road":"Downing Street","city":"London",
"suburb":"Westminster","postcode":"SW1A 2AA","state":"England","county":"Greater London","country":"United Kingdom","country_code":"gb"},
"formatted":"10 Downing Street, London","geometry":{"lat":51.5034,"lng":-0.1276},
"bounds":{"northeast":{"lat":51.504,"lng":-0.127},"southwest":{"lat":51.503,"lng":-0.128}},
"annotations":{"timezone":{"name":"Europe/London"}}}]}`))
	p := must(geocoder.NewOpenCage(geocoder.OpenCageConfig{APIKey: key, URL: srv.URL}))
	res, err := p.Geocode(context.Background(), geocoder.NewGeocodeQuery("10 Downing Street").WithLocale("en").WithData("countrycode", "GB"))
	if err != nil {
		t.Fatal(err)
	}
	q, _, path := srv.last()
	if path != "/geocode/v1/json" || q.Get("key") != key || q.Get("countrycode") != "gb" || q.Get("language") != "en" {
		t.Errorf("request = %s %v", path, q)
	}
	a := res[0]
	if a.StreetNumber != "10" || a.StreetName != "Downing Street" || a.Locality != "London" || a.SubLocality != "Westminster" ||
		a.CountryCode != "GB" || a.Timezone != "Europe/London" || a.Bounds == nil || a.Bounds.North != 51.504 {
		t.Errorf("address = %+v", a)
	}
	if l, _ := a.AdminLevel(2); l.Name != "Greater London" {
		t.Errorf("level 2 = %+v", l)
	}
	if _, err := p.Reverse(context.Background(), must(geocoder.NewReverseQuery(51.5034, -0.1276))); err != nil {
		t.Fatal(err)
	}
	if q, _, _ := srv.last(); q.Get("q") != "51.5034,-0.1276" {
		t.Errorf("reverse q = %v", q)
	}
}

func TestHereUsesItsOwnHosts(t *testing.T) {
	body := `{"items":[{"id":"here:af:abc","address":{"label":"Invalidenstrasse 116, 10115 Berlin, Germany","countryCode":"DEU","countryName":"Germany",
"stateCode":"BE","state":"Berlin","county":"Berlin","city":"Berlin","district":"Mitte","street":"Invalidenstrasse","postalCode":"10115","houseNumber":"116"},
"position":{"lat":52.53041,"lng":13.38527},"mapView":{"west":13.38,"south":52.52,"east":13.39,"north":52.54}}]}`
	geo := newFake(t, jsonBody(body))
	rev := newFake(t, jsonBody(body))
	p := must(geocoder.NewHere(geocoder.HereConfig{APIKey: key, GeocodeURL: geo.URL, ReverseURL: rev.URL}))
	res, err := p.Geocode(context.Background(), geocoder.NewGeocodeQuery("Invalidenstrasse 116 Berlin").WithLocale("de").WithData("countries", "deu"))
	if err != nil {
		t.Fatal(err)
	}
	q, _, path := geo.last()
	if path != "/v1/geocode" || q.Get("apiKey") != key || q.Get("lang") != "de" || q.Get("in") != "countryCode:DEU" {
		t.Errorf("request = %s %v", path, q)
	}
	a := res[0]
	if lat, _ := a.Latitude(); lat != 52.53041 || a.StreetNumber != "116" || a.SubLocality != "Mitte" || a.CountryCode != "DEU" ||
		a.Bounds == nil || a.Bounds.West != 13.38 {
		t.Errorf("address = %+v", a)
	}
	if l, _ := a.AdminLevel(1); l.Code != "BE" {
		t.Errorf("level 1 = %+v", l)
	}
	if r, err := p.Reverse(context.Background(), must(geocoder.NewReverseQuery(52.53041, 13.38527))); err != nil || len(r) != 1 {
		t.Fatalf("reverse = %v, %v", r, err)
	}
	q, _, path = rev.last()
	if path != "/v1/revgeocode" || q.Get("at") != "52.53041,13.38527" || q.Get("apiKey") != key {
		t.Errorf("reverse request = %s %v", path, q)
	}
}

func TestBingMapsIsLatitudeFirst(t *testing.T) {
	body := `{"statusCode":200,"resourceSets":[{"estimatedTotal":1,"resources":[{"bbox":[47.6367,-122.1370,47.6444,-122.1217],
"point":{"type":"Point","coordinates":[47.6405,-122.1293]},
"address":{"addressLine":"1 Microsoft Way","adminDistrict":"WA","adminDistrict2":"King Co.","countryRegion":"United States","countryRegionIso2":"US",
"formattedAddress":"1 Microsoft Way, Redmond, WA 98052","locality":"Redmond","postalCode":"98052"}}]}]}`
	srv := newFake(t, jsonBody(body))
	p := must(geocoder.NewBingMaps(geocoder.BingMapsConfig{APIKey: key, URL: srv.URL}))
	res, err := p.Geocode(context.Background(), geocoder.NewGeocodeQuery("1 Microsoft Way Redmond").WithLimit(3).WithLocale("en-US"))
	if err != nil {
		t.Fatal(err)
	}
	q, _, path := srv.last()
	if path != "/REST/v1/Locations" || q.Get("query") != "1 Microsoft Way Redmond" || q.Get("maxResults") != "3" || q.Get("culture") != "en-US" || q.Get("key") != key {
		t.Errorf("request = %s %v", path, q)
	}
	a := res[0]
	lat, _ := a.Latitude()
	lon, _ := a.Longitude()
	if lat != 47.6405 || lon != -122.1293 || a.StreetName != "1 Microsoft Way" || a.CountryCode != "US" ||
		a.Bounds == nil || a.Bounds.South != 47.6367 || a.Bounds.East != -122.1217 {
		t.Errorf("address = %+v", a)
	}
	if r, err := p.Reverse(context.Background(), must(geocoder.NewReverseQuery(47.6405, -122.1293))); err != nil || len(r) != 1 {
		t.Fatalf("reverse = %v, %v", r, err)
	}
	if _, _, path := srv.last(); path != "/REST/v1/Locations/47.6405,-122.1293" {
		t.Errorf("reverse path = %s", path)
	}
}

func TestGeoPluginGeocodesIPAddressesOnly(t *testing.T) {
	srv := newFake(t, jsonBody(`{"geoplugin_status":200,"geoplugin_city":"Mountain View","geoplugin_regionName":"California","geoplugin_regionCode":"CA",
"geoplugin_countryCode":"US","geoplugin_countryName":"United States","geoplugin_latitude":"37.386","geoplugin_longitude":"-122.0838","geoplugin_timezone":"America/Los_Angeles"}`))
	p := must(geocoder.NewGeoPlugin(geocoder.GeoPluginConfig{URL: srv.URL + "/json.gp"}))
	res, err := p.Geocode(context.Background(), geocoder.NewGeocodeQuery("8.8.8.8"))
	if err != nil || len(res) != 1 {
		t.Fatalf("res = %v, %v", res, err)
	}
	if q, _, _ := srv.last(); q.Get("ip") != "8.8.8.8" {
		t.Errorf("query = %v", q)
	}
	if lat, _ := res[0].Latitude(); lat != 37.386 || res[0].Locality != "Mountain View" || res[0].Timezone != "America/Los_Angeles" {
		t.Errorf("address = %+v", res[0])
	}
	before := srv.count()
	if r, err := p.Geocode(context.Background(), geocoder.NewGeocodeQuery("192.168.1.1")); err != nil || len(r) != 0 || srv.count() != before {
		t.Errorf("private = %v, %v", r, err)
	}
	if _, err := p.Geocode(context.Background(), geocoder.NewGeocodeQuery("Ankara")); !errors.Is(err, geocoder.ErrUnsupported) {
		t.Errorf("text = %v", err)
	}
	if _, err := p.Reverse(context.Background(), must(geocoder.NewReverseQuery(1, 1))); !errors.Is(err, geocoder.ErrUnsupported) {
		t.Errorf("reverse = %v", err)
	}
}

func TestInvalidEndpointsAreRejected(t *testing.T) {
	if _, err := geocoder.NewGoogleMaps(geocoder.GoogleMapsConfig{URL: "ftp://x"}); !errors.Is(err, geocoder.ErrInvalidConfig) {
		t.Errorf("err = %v", err)
	}
	if _, err := geocoder.NewMapbox(geocoder.MapboxConfig{}, geocoder.WithTimeout(-1)); !errors.Is(err, geocoder.ErrInvalidConfig) {
		t.Errorf("err = %v", err)
	}
}
