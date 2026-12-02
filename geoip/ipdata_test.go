package geoip_test

import (
	"context"
	"errors"
	"net/url"
	"testing"

	"github.com/ozkanozcan/ozsuite-go/geoip"
)

func TestIPDataLocate(t *testing.T) {
	srv, last := serve(t, 200, `{"ip":"8.8.8.8","city":"Mountain View","region":"California","region_code":"CA","country_name":"United States",
	"country_code":"US","continent_code":"NA","latitude":37.38,"longitude":-122.08,"postal":"94035",
	"time_zone":{"name":"America/Los_Angeles"},"currency":{"code":"USD"}}`)
	d, err := geoip.NewIPData(geoip.IPDataConfig{Key: "data-key", URL: srv.URL})
	if err != nil {
		t.Fatal(err)
	}

	loc, err := d.Locate(context.Background(), mustAddr(t, "8.8.8.8"))
	if err != nil {
		t.Fatal(err)
	}
	want := geoip.Location{IP: "8.8.8.8", ISOCode: "US", Country: "United States", City: "Mountain View", State: "CA", StateName: "California",
		PostalCode: "94035", Lat: 37.38, Lon: -122.08, Timezone: "America/Los_Angeles", Continent: "NA", Currency: "USD", Driver: "ipdata"}
	if loc != want {
		t.Fatalf("got %+v\nwant %+v", loc, want)
	}

	req := last()
	if req.Method != "GET" || req.Path != "/8.8.8.8" {
		t.Errorf("request %s %s", req.Method, req.Path)
	}
	if q, _ := url.ParseQuery(req.Query); q.Get("api-key") != "data-key" {
		t.Errorf("query = %q", req.Query)
	}
}

func TestIPDataErrors(t *testing.T) {
	tests := []struct {
		name     string
		status   int
		body     string
		notFound bool
		auth     bool
		limited  bool
		message  string
	}{
		{"missing", 404, `{"message":"nothing"}`, true, false, false, ""},
		{"bad key", 401, `{"message":"You have not provided a valid API Key."}`, false, true, false, "You have not provided a valid API Key."},
		{"quota", 429, `{"message":"You have exceeded your quota"}`, false, false, true, "You have exceeded your quota"},
		{"private", 400, `{"message":"10.0.0.1 is a private IP address"}`, false, false, false, "10.0.0.1 is a private IP address"},
		{"empty", 200, `{"ip":"8.8.8.8"}`, true, false, false, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv, _ := serve(t, tt.status, tt.body)
			d, _ := geoip.NewIPData(geoip.IPDataConfig{Key: "k", URL: srv.URL})

			_, err := d.Locate(context.Background(), mustAddr(t, "8.8.8.8"))
			if tt.notFound {
				if !errors.Is(err, geoip.ErrNotFound) {
					t.Fatalf("err = %v, want ErrNotFound", err)
				}

				return
			}
			var apiErr *geoip.APIError
			if !errors.As(err, &apiErr) || apiErr.Message != tt.message {
				t.Fatalf("err = %v, want *APIError with message %q", err, tt.message)
			}
			if errors.Is(err, geoip.ErrAuth) != tt.auth || errors.Is(err, geoip.ErrRateLimited) != tt.limited {
				t.Errorf("auth=%v limited=%v", errors.Is(err, geoip.ErrAuth), errors.Is(err, geoip.ErrRateLimited))
			}
		})
	}
}

func TestIPDataRequiresKey(t *testing.T) {
	if _, err := geoip.NewIPData(geoip.IPDataConfig{}); !errors.Is(err, geoip.ErrInvalidConfig) {
		t.Fatalf("err = %v, want ErrInvalidConfig", err)
	}
	d, err := geoip.NewIPData(geoip.IPDataConfig{Key: "k"})
	if err != nil || d.Name() != "ipdata" {
		t.Fatalf("defaults: %v", err)
	}
}
