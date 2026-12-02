package geoip_test

import (
	"context"
	"errors"
	"net/url"
	"testing"

	"github.com/ozkanozcan/ozsuite-go/geoip"
)

func TestIPGeolocationLocate(t *testing.T) {
	srv, last := serve(t, 200, `{"ip":"8.8.8.8","continent_code":"NA","country_code2":"US","country_name":"United States","state_prov":"California",
	"state_code":"US-CA","city":"Mountain View","zipcode":"94043-1351","latitude":"37.42240","longitude":"-122.08421",
	"time_zone":{"name":"America/Los_Angeles"},"currency":{"code":"USD"}}`)
	d, err := geoip.NewIPGeolocation(geoip.IPGeolocationConfig{Key: "geo-key", URL: srv.URL + "/ipgeo"})
	if err != nil {
		t.Fatal(err)
	}

	loc, err := d.Locate(context.Background(), mustAddr(t, "8.8.8.8"))
	if err != nil {
		t.Fatal(err)
	}
	want := geoip.Location{IP: "8.8.8.8", ISOCode: "US", Country: "United States", City: "Mountain View", State: "CA", StateName: "California",
		PostalCode: "94043-1351", Lat: 37.4224, Lon: -122.08421, Timezone: "America/Los_Angeles", Continent: "NA", Currency: "USD", Driver: "ipgeolocation"}
	if loc != want {
		t.Fatalf("got %+v\nwant %+v", loc, want)
	}

	req := last()
	if req.Method != "GET" || req.Path != "/ipgeo" {
		t.Errorf("request %s %s", req.Method, req.Path)
	}
	if q, _ := url.ParseQuery(req.Query); q.Get("apiKey") != "geo-key" || q.Get("ip") != "8.8.8.8" {
		t.Errorf("query = %q", req.Query)
	}
}

func TestIPGeolocationNumericCoordinates(t *testing.T) {
	srv, _ := serve(t, 200, `{"country_code2":"TR","latitude":41.01,"longitude":28.97,"state_code":"TR34"}`)
	d, _ := geoip.NewIPGeolocation(geoip.IPGeolocationConfig{Key: "k", URL: srv.URL})

	loc, err := d.Locate(context.Background(), mustAddr(t, "1.2.3.4"))
	if err != nil {
		t.Fatal(err)
	}
	if loc.Lat != 41.01 || loc.Lon != 28.97 || loc.State != "TR34" || loc.Currency != "TRY" {
		t.Errorf("unexpected %+v", loc)
	}
}

func TestIPGeolocationErrors(t *testing.T) {
	tests := []struct {
		name     string
		status   int
		body     string
		notFound bool
		auth     bool
		limited  bool
	}{
		{"bogon", 423, `{"message":"Provided IP address is a bogon IP address."}`, true, false, false},
		{"bad key", 401, `{"message":"Provided API key is not valid."}`, false, true, false},
		{"limit", 429, `{"message":"limit"}`, false, false, true},
		{"empty", 200, `{"ip":"8.8.8.8"}`, true, false, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv, _ := serve(t, tt.status, tt.body)
			d, _ := geoip.NewIPGeolocation(geoip.IPGeolocationConfig{Key: "k", URL: srv.URL})

			_, err := d.Locate(context.Background(), mustAddr(t, "8.8.8.8"))
			if tt.notFound {
				if !errors.Is(err, geoip.ErrNotFound) {
					t.Fatalf("err = %v, want ErrNotFound", err)
				}

				return
			}
			var apiErr *geoip.APIError
			if !errors.As(err, &apiErr) || apiErr.Message == "" {
				t.Fatalf("err = %v, want *APIError with a message", err)
			}
			if errors.Is(err, geoip.ErrAuth) != tt.auth || errors.Is(err, geoip.ErrRateLimited) != tt.limited {
				t.Errorf("auth=%v limited=%v", errors.Is(err, geoip.ErrAuth), errors.Is(err, geoip.ErrRateLimited))
			}
		})
	}
}

func TestIPGeolocationRequiresKey(t *testing.T) {
	if _, err := geoip.NewIPGeolocation(geoip.IPGeolocationConfig{}); !errors.Is(err, geoip.ErrInvalidConfig) {
		t.Fatalf("err = %v, want ErrInvalidConfig", err)
	}
	d, err := geoip.NewIPGeolocation(geoip.IPGeolocationConfig{Key: "k"})
	if err != nil || d.Name() != "ipgeolocation" {
		t.Fatalf("defaults: %v", err)
	}
}
