package geoip_test

import (
	"net/http"
	"testing"

	"github.com/ozkanozcan/ozsuite-go/geoip"
)

func TestLocationFromCloudflare(t *testing.T) {
	h := http.Header{}
	h.Set("CF-IPCountry", "tr")
	h.Set("CF-IPCity", "Istanbul")
	h.Set("CF-Region", "Istanbul")
	h.Set("CF-Region-Code", "34")
	h.Set("CF-Postal-Code", "34000")
	h.Set("CF-IPLatitude", "41.0082")
	h.Set("CF-IPLongitude", "28.9784")
	h.Set("CF-Timezone", "Europe/Istanbul")
	h.Set("CF-IPContinent", "eu")

	loc, ok := geoip.LocationFromCloudflare(h, " 1.2.3.4 ")
	if !ok {
		t.Fatal("expected a location")
	}
	want := geoip.Location{IP: "1.2.3.4", ISOCode: "TR", City: "Istanbul", State: "34", StateName: "Istanbul", PostalCode: "34000",
		Lat: 41.0082, Lon: 28.9784, Timezone: "Europe/Istanbul", Continent: "EU", Currency: "TRY", Driver: "cloudflare"}
	if loc != want {
		t.Fatalf("got %+v\nwant %+v", loc, want)
	}
}

func TestLocationFromCloudflareCountryOnly(t *testing.T) {
	loc, ok := geoip.LocationFromCloudflare(http.Header{"Cf-Ipcountry": {"DE"}}, "9.9.9.9")
	if !ok || loc.ISOCode != "DE" || loc.Currency != "EUR" || loc.HasCoordinates() {
		t.Fatalf("got %+v, %v", loc, ok)
	}
}

func TestLocationFromCloudflareUnusable(t *testing.T) {
	for name, h := range map[string]http.Header{
		"no headers": {},
		"unknown":    {"Cf-Ipcountry": {"XX"}},
		"tor":        {"Cf-Ipcountry": {"T1"}},
		"garbage":    {"Cf-Ipcountry": {"nope"}},
	} {
		if _, ok := geoip.LocationFromCloudflare(h, "9.9.9.9"); ok {
			t.Errorf("%s: expected no location", name)
		}
	}

	// A city without a known country is still useful.
	if loc, ok := geoip.LocationFromCloudflare(http.Header{"Cf-Ipcountry": {"XX"}, "Cf-Ipcity": {"Paris"}}, "9.9.9.9"); !ok || loc.City != "Paris" {
		t.Errorf("city only: %+v %v", loc, ok)
	}
}
