package geoip_test

import (
	"context"
	"errors"
	"testing"

	"github.com/ozkanozcan/ozsuite-go/geoip"
)

func TestIPInfoLocate(t *testing.T) {
	srv, last := serve(t, 200, `{"ip":"8.8.8.8","city":"Mountain View","region":"California","country":"US","loc":"37.4056,-122.0775","postal":"94043","timezone":"America/Los_Angeles"}`)
	d, err := geoip.NewIPInfo(geoip.IPInfoConfig{Token: "tok-123", URL: srv.URL})
	if err != nil {
		t.Fatal(err)
	}

	loc, err := d.Locate(context.Background(), mustAddr(t, "8.8.8.8"))
	if err != nil {
		t.Fatal(err)
	}
	want := geoip.Location{IP: "8.8.8.8", ISOCode: "US", City: "Mountain View", StateName: "California", PostalCode: "94043",
		Lat: 37.4056, Lon: -122.0775, Timezone: "America/Los_Angeles", Currency: "USD", Driver: "ipinfo"}
	if loc != want {
		t.Fatalf("got %+v\nwant %+v", loc, want)
	}

	req := last()
	if req.Method != "GET" || req.Path != "/8.8.8.8/json" || req.Query != "" {
		t.Errorf("request %s %s ?%s", req.Method, req.Path, req.Query)
	}
	if req.Header.Get("Authorization") != "Bearer tok-123" {
		t.Errorf("Authorization = %q", req.Header.Get("Authorization"))
	}
}

func TestIPInfoWithoutToken(t *testing.T) {
	srv, last := serve(t, 200, `{"ip":"8.8.8.8","country":"US","loc":"bad"}`)
	d, _ := geoip.NewIPInfo(geoip.IPInfoConfig{URL: srv.URL})

	loc, err := d.Locate(context.Background(), mustAddr(t, "8.8.8.8"))
	if err != nil {
		t.Fatal(err)
	}
	if loc.HasCoordinates() {
		t.Error("a malformed loc must not produce coordinates")
	}
	if _, ok := last().Header["Authorization"]; ok {
		t.Error("no token, no Authorization header")
	}
}

func TestIPInfoIPv6(t *testing.T) {
	srv, last := serve(t, 200, `{"country":"US"}`)
	d, _ := geoip.NewIPInfo(geoip.IPInfoConfig{URL: srv.URL})
	if _, err := d.Locate(context.Background(), mustAddr(t, "2606:4700:4700::1111")); err != nil {
		t.Fatal(err)
	}
	if last().Path != "/2606:4700:4700::1111/json" {
		t.Errorf("path = %q", last().Path)
	}
}

func TestIPInfoUnknown(t *testing.T) {
	for name, tt := range map[string]struct {
		status int
		body   string
	}{
		"404":   {404, `{"status":404}`},
		"bogon": {200, `{"ip":"10.0.0.1","bogon":true}`},
		"empty": {200, `{"ip":"8.8.8.8"}`},
	} {
		t.Run(name, func(t *testing.T) {
			srv, _ := serve(t, tt.status, tt.body)
			d, _ := geoip.NewIPInfo(geoip.IPInfoConfig{URL: srv.URL})
			if _, err := d.Locate(context.Background(), mustAddr(t, "8.8.8.8")); !errors.Is(err, geoip.ErrNotFound) {
				t.Fatalf("err = %v, want ErrNotFound", err)
			}
		})
	}
}

func TestIPInfoErrors(t *testing.T) {
	tests := []struct {
		name    string
		status  int
		body    string
		message string
		auth    bool
		limited bool
	}{
		{"rate limit", 429, `{"status":429,"error":{"title":"Rate limit exceeded","message":"You've hit your monthly limit"}}`, "You've hit your monthly limit", false, true},
		{"bad token", 401, `{"status":401,"error":{"title":"Unknown token","message":"The token is invalid"}}`, "The token is invalid", true, false},
		{"forbidden", 403, `{"status":403,"error":{"title":"Wrong ip"}}`, "Wrong ip", true, false},
		{"string error", 400, `{"error":"bad request"}`, "bad request", false, false},
		{"not json", 502, `Bad Gateway`, "", false, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv, _ := serve(t, tt.status, tt.body)
			d, _ := geoip.NewIPInfo(geoip.IPInfoConfig{Token: "secret-token", URL: srv.URL})

			_, err := d.Locate(context.Background(), mustAddr(t, "8.8.8.8"))
			var apiErr *geoip.APIError
			if !errors.As(err, &apiErr) {
				t.Fatalf("err = %v, want *APIError", err)
			}
			if apiErr.StatusCode != tt.status || apiErr.Message != tt.message || apiErr.Driver != "ipinfo" {
				t.Errorf("APIError = %+v", apiErr)
			}
			if errors.Is(err, geoip.ErrAuth) != tt.auth || errors.Is(err, geoip.ErrRateLimited) != tt.limited {
				t.Errorf("auth=%v limited=%v", errors.Is(err, geoip.ErrAuth), errors.Is(err, geoip.ErrRateLimited))
			}
		})
	}
}

func TestIPInfoDefaults(t *testing.T) {
	d, err := geoip.NewIPInfo(geoip.IPInfoConfig{})
	if err != nil || d.Name() != "ipinfo" {
		t.Fatalf("NewIPInfo defaults: %v", err)
	}
	if _, err := geoip.NewIPInfo(geoip.IPInfoConfig{URL: "not a url"}); !errors.Is(err, geoip.ErrInvalidConfig) {
		t.Errorf("err = %v, want ErrInvalidConfig", err)
	}
}
