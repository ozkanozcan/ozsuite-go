package geoip_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/ozkanozcan/ozsuite-go/geoip"
)

const maxMindBody = `{
  "city": {"names": {"en": "Boxford", "de": "Boxford-DE"}},
  "continent": {"code": "EU", "names": {"en": "Europe"}},
  "country": {"iso_code": "GB", "names": {"en": "United Kingdom", "de": "Vereinigtes Koenigreich"}},
  "location": {"latitude": 51.75, "longitude": -1.25, "time_zone": "Europe/London"},
  "postal": {"code": "OX1"},
  "subdivisions": [{"iso_code": "ENG", "names": {"en": "England"}}, {"iso_code": "WBK", "names": {"en": "West Berkshire"}}],
  "traits": {"ip_address": "2.125.160.216"}
}`

func newMaxMindAPI(t *testing.T, url, locale string) *geoip.MaxMindAPI {
	t.Helper()

	d, err := geoip.NewMaxMindAPI(geoip.MaxMindAPIConfig{AccountID: "123456", LicenseKey: "super-secret-key", Locale: locale, URL: url})
	if err != nil {
		t.Fatal(err)
	}

	return d
}

func TestMaxMindAPILocate(t *testing.T) {
	srv, last := serve(t, 200, maxMindBody)
	d := newMaxMindAPI(t, srv.URL+"/geoip/v2.1/city/", "")

	loc, err := d.Locate(context.Background(), mustAddr(t, "2.125.160.216"))
	if err != nil {
		t.Fatal(err)
	}
	want := geoip.Location{IP: "2.125.160.216", ISOCode: "GB", Country: "United Kingdom", City: "Boxford", State: "ENG", StateName: "England",
		PostalCode: "OX1", Lat: 51.75, Lon: -1.25, Timezone: "Europe/London", Continent: "EU", Currency: "GBP", Driver: "maxmind_api"}
	if loc != want {
		t.Fatalf("got %+v\nwant %+v", loc, want)
	}

	req := last()
	if req.Method != "GET" || req.Path != "/geoip/v2.1/city/2.125.160.216" {
		t.Errorf("request %s %s", req.Method, req.Path)
	}
	if req.User != "123456" || req.Pass != "super-secret-key" {
		t.Errorf("basic auth = %q / %q", req.User, req.Pass)
	}
	if req.Header.Get("Accept") != "application/json" || !strings.HasPrefix(req.Header.Get("User-Agent"), "ozsuite-go-geoip/") {
		t.Errorf("headers = %v", req.Header)
	}
	if req.Query != "" {
		t.Errorf("credentials must not be in the URL, query = %q", req.Query)
	}
}

func TestMaxMindAPILocale(t *testing.T) {
	srv, _ := serve(t, 200, maxMindBody)
	loc, err := newMaxMindAPI(t, srv.URL, "de").Locate(context.Background(), mustAddr(t, "2.125.160.216"))
	if err != nil {
		t.Fatal(err)
	}
	if loc.Country != "Vereinigtes Koenigreich" || loc.City != "Boxford-DE" || loc.StateName != "England" {
		t.Fatalf("German names with English fallback expected, got %+v", loc)
	}
}

func TestMaxMindAPIUnknown(t *testing.T) {
	for name, tt := range map[string]struct {
		status int
		body   string
	}{
		"404":      {404, `{"code":"IP_ADDRESS_NOT_FOUND","error":"not found"}`},
		"reserved": {400, `{"code":"IP_ADDRESS_RESERVED","error":"reserved"}`},
		"empty":    {200, `{}`},
	} {
		t.Run(name, func(t *testing.T) {
			srv, _ := serve(t, tt.status, tt.body)
			_, err := newMaxMindAPI(t, srv.URL, "").Locate(context.Background(), mustAddr(t, "8.8.8.8"))
			if !errors.Is(err, geoip.ErrNotFound) {
				t.Fatalf("err = %v, want ErrNotFound", err)
			}
		})
	}
}

func TestMaxMindAPIErrors(t *testing.T) {
	tests := []struct {
		name      string
		status    int
		body      string
		code      string
		auth      bool
		limited   bool
		permanent bool
	}{
		{"unauthorized", 401, `{"code":"AUTHORIZATION_INVALID","error":"Your account ID or license key could not be authenticated."}`, "AUTHORIZATION_INVALID", true, false, true},
		{"missing account", 401, `{"code":"ACCOUNT_ID_REQUIRED","error":"x"}`, "ACCOUNT_ID_REQUIRED", true, false, true},
		{"out of queries", 402, `{"code":"OUT_OF_QUERIES","error":"x"}`, "OUT_OF_QUERIES", false, true, false},
		{"insufficient funds", 402, `{"code":"INSUFFICIENT_FUNDS","error":"x"}`, "INSUFFICIENT_FUNDS", false, true, false},
		{"permission", 403, `{"code":"PERMISSION_REQUIRED","error":"x"}`, "PERMISSION_REQUIRED", true, false, true},
		{"invalid ip", 400, `{"code":"IP_ADDRESS_INVALID","error":"x"}`, "IP_ADDRESS_INVALID", false, false, true},
		{"server error", 503, `<html>down</html>`, "", false, false, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv, _ := serve(t, tt.status, tt.body)
			_, err := newMaxMindAPI(t, srv.URL, "").Locate(context.Background(), mustAddr(t, "8.8.8.8"))

			var apiErr *geoip.APIError
			if !errors.As(err, &apiErr) {
				t.Fatalf("err = %v, want *APIError", err)
			}
			if apiErr.StatusCode != tt.status || apiErr.Code != tt.code || apiErr.Driver != "maxmind_api" {
				t.Errorf("APIError = %+v", apiErr)
			}
			if errors.Is(err, geoip.ErrAuth) != tt.auth || errors.Is(err, geoip.ErrRateLimited) != tt.limited || isPermanent(err) != tt.permanent {
				t.Errorf("auth=%v limited=%v permanent=%v", errors.Is(err, geoip.ErrAuth), errors.Is(err, geoip.ErrRateLimited), isPermanent(err))
			}
			if strings.Contains(err.Error(), "super-secret-key") {
				t.Error("the license key leaked into the error")
			}
		})
	}
}

func TestMaxMindAPIBadJSON(t *testing.T) {
	srv, _ := serve(t, 200, `not json`)
	_, err := newMaxMindAPI(t, srv.URL, "").Locate(context.Background(), mustAddr(t, "8.8.8.8"))

	var apiErr *geoip.APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("err = %v, want *APIError", err)
	}
}

func TestMaxMindAPIConfigValidation(t *testing.T) {
	for name, cfg := range map[string]geoip.MaxMindAPIConfig{
		"no account": {LicenseKey: "k"},
		"no key":     {AccountID: "1"},
		"bad locale": {AccountID: "1", LicenseKey: "k", Locale: "xx"},
		"bad url":    {AccountID: "1", LicenseKey: "k", URL: "ftp://example.com"},
	} {
		if _, err := geoip.NewMaxMindAPI(cfg); !errors.Is(err, geoip.ErrInvalidConfig) {
			t.Errorf("%s: err = %v, want ErrInvalidConfig", name, err)
		}
	}

	d, err := geoip.NewMaxMindAPI(geoip.MaxMindAPIConfig{AccountID: "1", LicenseKey: "k"})
	if err != nil || d.Name() != "maxmind_api" {
		t.Fatalf("defaults: %v", err)
	}
}
