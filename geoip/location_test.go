package geoip_test

import (
	"encoding/json"
	"testing"

	"github.com/ozkanozcan/ozsuite-go/geoip"
)

func TestDefaultLocation(t *testing.T) {
	d := geoip.DefaultLocation()
	if !d.Default || d.City != "New Haven" || d.ISOCode != "US" || d.Timezone != "America/New_York" || d.Currency != "USD" {
		t.Fatalf("unexpected default location: %+v", d)
	}
	if !d.IsKnown() || !d.HasCoordinates() {
		t.Fatal("the default location should be known and have coordinates")
	}
}

func TestLocationString(t *testing.T) {
	tests := []struct {
		loc  geoip.Location
		want string
	}{
		{geoip.Location{IP: "1.1.1.1", City: "London", StateName: "England", Country: "United Kingdom"}, "London, England, United Kingdom"},
		{geoip.Location{IP: "1.1.1.1", Country: "Sweden"}, "Sweden"},
		{geoip.Location{IP: "1.1.1.1"}, "1.1.1.1"},
	}
	for _, tt := range tests {
		if got := tt.loc.String(); got != tt.want {
			t.Errorf("String() = %q, want %q", got, tt.want)
		}
	}
}

func TestLocationKnown(t *testing.T) {
	if (geoip.Location{IP: "1.1.1.1"}).IsKnown() {
		t.Error("a bare IP is not known")
	}
	for _, loc := range []geoip.Location{{ISOCode: "GB"}, {Country: "UK"}, {City: "X"}, {Lat: 1}, {Lon: -1}} {
		if !loc.IsKnown() {
			t.Errorf("%+v should be known", loc)
		}
	}
	if (geoip.Location{}).HasCoordinates() {
		t.Error("(0,0) means unknown coordinates")
	}
}

func TestLocationJSONRoundTrip(t *testing.T) {
	in := geoip.Location{IP: "81.2.69.142", ISOCode: "GB", Country: "United Kingdom", City: "London", State: "ENG",
		StateName: "England", PostalCode: "X", Lat: 51.5, Lon: -0.09, Timezone: "Europe/London", Continent: "EU",
		Currency: "GBP", Driver: "maxmind_database"}

	data, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	var keys map[string]any
	if err := json.Unmarshal(data, &keys); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"ip", "iso_code", "country", "city", "state", "state_name", "postal_code", "lat", "lon", "timezone", "continent", "currency", "default", "driver"} {
		if _, ok := keys[k]; !ok {
			t.Errorf("JSON is missing key %q", k)
		}
	}

	var out geoip.Location
	if err := json.Unmarshal(data, &out); err != nil {
		t.Fatal(err)
	}
	if out != in {
		t.Fatalf("round trip changed the location: %+v != %+v", out, in)
	}
}

func TestLocationToMap(t *testing.T) {
	m := geoip.Location{IP: "1.1.1.1", ISOCode: "AU", Lat: -27.5, Default: true}.ToMap()
	if m["ip"] != "1.1.1.1" || m["iso_code"] != "AU" || m["lat"] != -27.5 || m["default"] != true {
		t.Fatalf("unexpected map: %v", m)
	}
	if _, ok := m["driver"]; ok {
		t.Error("an empty driver should be left out")
	}
	if len(m) != 13 {
		t.Errorf("len = %d, want 13 keys", len(m))
	}
	if (geoip.Location{Driver: "x"}).ToMap()["driver"] != "x" {
		t.Error("a driver should be included")
	}
}
