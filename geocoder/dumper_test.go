package geocoder_test

import (
	"encoding/binary"
	"encoding/json"
	"math"
	"reflect"
	"strings"
	"testing"

	"github.com/ozkanozcan/ozsuite-go/geocoder"
)

func sample() geocoder.Address {
	c, _ := geocoder.NewCoordinates(51.5034, -0.1276)
	a := geocoder.Address{
		ProvidedBy: "fake", Coordinates: &c, Bounds: &geocoder.Bounds{South: 51, West: -0.5, North: 52, East: 0.5},
		StreetNumber: "10", StreetName: "Downing & Sons <Street>", Locality: "London", PostalCode: "SW1A 2AA",
		Country: "United Kingdom", CountryCode: "GB",
	}
	a.AddAdminLevel(1, "England", "ENG")

	return a
}

func TestGeoJSONIsAFeatureWithALonLatPoint(t *testing.T) {
	var f map[string]any
	if err := json.Unmarshal([]byte(geocoder.GeoJSON{}.Dump(sample())), &f); err != nil {
		t.Fatal(err)
	}
	geometry := f["geometry"].(map[string]any)
	props := f["properties"].(map[string]any)
	if f["type"] != "Feature" || geometry["type"] != "Point" || !reflect.DeepEqual(geometry["coordinates"], []any{-0.1276, 51.5034}) ||
		!reflect.DeepEqual(f["bbox"], []any{-0.5, 51.0, 0.5, 52.0}) || props["streetNumber"] != "10" || props["countryCode"] != "GB" {
		t.Errorf("feature = %v", f)
	}
	if props["adminLevels"].([]any)[0].(map[string]any)["code"] != "ENG" {
		t.Errorf("adminLevels = %v", props["adminLevels"])
	}
	if _, ok := props["timezone"]; ok {
		t.Error("empty parts must be left out")
	}

	var c map[string]any
	_ = json.Unmarshal([]byte(geocoder.GeoJSON{}.Collection([]geocoder.Address{sample(), sample()})), &c)
	if c["type"] != "FeatureCollection" || len(c["features"].([]any)) != 2 {
		t.Errorf("collection = %v", c)
	}
}

func TestGeoJSONWithoutCoordinatesHasANullGeometry(t *testing.T) {
	out := geocoder.GeoJSON{}.Dump(geocoder.Address{ProvidedBy: "x"})
	if !strings.Contains(out, `"geometry":null`) || strings.Contains(out, "bbox") {
		t.Errorf("out = %s", out)
	}
}

func TestWKTAndWKB(t *testing.T) {
	if got := (geocoder.WKT{}).Dump(sample()); got != "POINT(-0.1276 51.5034)" {
		t.Errorf("wkt = %s", got)
	}
	if got := (geocoder.WKT{}).Dump(geocoder.Address{}); got != "POINT EMPTY" {
		t.Errorf("empty wkt = %s", got)
	}
	b := (geocoder.WKB{}).Bytes(sample())
	if len(b) != 21 || b[0] != 1 || binary.LittleEndian.Uint32(b[1:5]) != 1 ||
		math.Float64frombits(binary.LittleEndian.Uint64(b[5:13])) != -0.1276 || math.Float64frombits(binary.LittleEndian.Uint64(b[13:21])) != 51.5034 {
		t.Errorf("wkb = %x", b)
	}
	if hex := (geocoder.WKB{}).Dump(sample()); len(hex) != 42 || !strings.HasPrefix(hex, "0101000000") {
		t.Errorf("hex = %s", hex)
	}
	if e := (geocoder.WKB{}).Bytes(geocoder.Address{}); !math.IsNaN(math.Float64frombits(binary.LittleEndian.Uint64(e[5:13]))) {
		t.Error("empty point must be NaN")
	}
}

func TestGPXAndKML(t *testing.T) {
	gpx := geocoder.GPX{}.Dump(sample())
	for _, want := range []string{`<?xml version="1.0" encoding="UTF-8"?>`, `xmlns="http://www.topografix.com/GPX/1/1"`, `version="1.1"`,
		`<wpt lat="51.5034" lon="-0.1276">`, `<bounds minlat="51" minlon="-0.5" maxlat="52" maxlon="0.5"/>`,
		"10 Downing &amp; Sons &lt;Street&gt;, SW1A 2AA, London, United Kingdom"} {
		if !strings.Contains(gpx, want) {
			t.Errorf("gpx lacks %q", want)
		}
	}
	if strings.Contains(geocoder.GPX{}.Dump(geocoder.Address{}), "<wpt") {
		t.Error("no waypoint without coordinates")
	}

	kml := geocoder.KML{}.Dump(sample())
	for _, want := range []string{`xmlns="http://www.opengis.net/kml/2.2"`, "<Point><coordinates>-0.1276,51.5034</coordinates></Point>", "<name>10 Downing &amp; Sons &lt;Street&gt;"} {
		if !strings.Contains(kml, want) {
			t.Errorf("kml lacks %q", want)
		}
	}
	if strings.Contains(geocoder.KML{}.Dump(geocoder.Address{}), "<Point>") {
		t.Error("no point without coordinates")
	}
	a := sample()
	a.FormattedAddress = "Ten Downing Street"
	if !strings.Contains(geocoder.KML{}.Dump(a), "<name>Ten Downing Street</name>") {
		t.Error("formatted address is the preferred label")
	}
}

func TestNewDumperByName(t *testing.T) {
	for _, n := range []string{"geojson", "gpx", "kml", "wkb", "wkt"} {
		if _, err := geocoder.NewDumper(n); err != nil {
			t.Errorf("%s: %v", n, err)
		}
	}
	if _, err := geocoder.NewDumper("GEOJSON"); err == nil {
		t.Error("names are case sensitive like the PHP package")
	}
}

func TestQueryCacheKeysAreStable(t *testing.T) {
	a := geocoder.NewGeocodeQuery(" Ankara ").WithData("b", "2").WithData("a", "1").WithLocale("tr")
	b := geocoder.NewGeocodeQuery("ankara").WithData("a", "1").WithData("b", "2").WithLocale("tr")
	if a.CacheKey() != b.CacheKey() {
		t.Errorf("%q != %q", a.CacheKey(), b.CacheKey())
	}
	if a.CacheKey() == a.WithLimit(3).CacheKey() {
		t.Error("the limit is part of the key")
	}
	orig := geocoder.NewGeocodeQuery("x")
	_ = orig.WithData("k", "v")
	if orig.Data != nil {
		t.Error("WithData must not change the receiver")
	}
}
