package geoip_test

import (
	"context"
	"errors"
	"net/url"
	"testing"

	"github.com/ozkanozcan/ozsuite-go/geoip"
)

const ipAPIBody = `{"status":"success","country":"United States","countryCode":"US","region":"CA","regionName":"California","city":"Mountain View","zip":"94043","lat":37.4192,"lon":-122.0574,"timezone":"America/Los_Angeles","currency":"USD","query":"8.8.8.8"}`

func TestIPAPILocate(t *testing.T) {
	srv, last := serve(t, 200, ipAPIBody)
	d, err := geoip.NewIPAPI(geoip.IPAPIConfig{Key: "paid-key", URL: srv.URL + "/json/"})
	if err != nil {
		t.Fatal(err)
	}

	loc, err := d.Locate(context.Background(), mustAddr(t, "8.8.8.8"))
	if err != nil {
		t.Fatal(err)
	}
	want := geoip.Location{IP: "8.8.8.8", ISOCode: "US", Country: "United States", City: "Mountain View", State: "CA", StateName: "California",
		PostalCode: "94043", Lat: 37.4192, Lon: -122.0574, Timezone: "America/Los_Angeles", Currency: "USD", Driver: "ip_api"}
	if loc != want {
		t.Fatalf("got %+v\nwant %+v", loc, want)
	}

	req := last()
	if req.Method != "GET" || req.Path != "/json/8.8.8.8" {
		t.Errorf("request %s %s", req.Method, req.Path)
	}
	q, _ := url.ParseQuery(req.Query)
	if q.Get("key") != "paid-key" || q.Get("fields") == "" {
		t.Errorf("query = %v", q)
	}
}

func TestIPAPIWithoutKeyAndCurrencyFallback(t *testing.T) {
	srv, last := serve(t, 200, `{"status":"success","countryCode":"TR","country":"Turkey","query":"1.2.3.4"}`)
	d, _ := geoip.NewIPAPI(geoip.IPAPIConfig{URL: srv.URL})

	loc, err := d.Locate(context.Background(), mustAddr(t, "1.2.3.4"))
	if err != nil {
		t.Fatal(err)
	}
	if loc.Currency != "TRY" {
		t.Errorf("Currency = %q, want TRY from the country table", loc.Currency)
	}
	if q, _ := url.ParseQuery(last().Query); q.Has("key") {
		t.Error("no key, no key parameter")
	}
}

func TestIPAPIFailures(t *testing.T) {
	tests := []struct {
		name      string
		status    int
		body      string
		notFound  bool
		message   string
		limited   bool
		permanent bool
	}{
		{"private", 200, `{"status":"fail","message":"private range","query":"10.0.0.1"}`, true, "", false, true},
		{"reserved", 200, `{"status":"fail","message":"reserved range"}`, true, "", false, true},
		{"invalid", 200, `{"status":"fail","message":"invalid query"}`, false, "invalid query", false, true},
		{"fail without message", 200, `{"status":"fail"}`, false, "lookup failed", false, true},
		{"rate limited", 429, ``, false, "", true, false},
		{"server error", 500, `oops`, false, "", false, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv, _ := serve(t, tt.status, tt.body)
			d, _ := geoip.NewIPAPI(geoip.IPAPIConfig{URL: srv.URL})

			_, err := d.Locate(context.Background(), mustAddr(t, "8.8.8.8"))
			if tt.notFound {
				if !errors.Is(err, geoip.ErrNotFound) {
					t.Fatalf("err = %v, want ErrNotFound", err)
				}

				return
			}
			var apiErr *geoip.APIError
			if !errors.As(err, &apiErr) {
				t.Fatalf("err = %v, want *APIError", err)
			}
			if apiErr.Message != tt.message || errors.Is(err, geoip.ErrRateLimited) != tt.limited || isPermanent(err) != tt.permanent {
				t.Errorf("APIError = %+v limited=%v permanent=%v", apiErr, errors.Is(err, geoip.ErrRateLimited), isPermanent(err))
			}
		})
	}
}

func TestIPAPIDefaults(t *testing.T) {
	d, err := geoip.NewIPAPI(geoip.IPAPIConfig{})
	if err != nil || d.Name() != "ip_api" {
		t.Fatalf("defaults: %v", err)
	}
}
