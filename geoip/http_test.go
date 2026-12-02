package geoip_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ozkanozcan/ozsuite-go/geoip"
)

func TestTransportErrorsDoNotLeakKeys(t *testing.T) {
	srv, _ := serve(t, 200, `{}`)
	url := srv.URL
	srv.Close() // connection refused

	d, err := geoip.NewIPData(geoip.IPDataConfig{Key: "leaky-key-123", URL: url})
	if err != nil {
		t.Fatal(err)
	}
	_, err = d.Locate(context.Background(), mustAddr(t, "8.8.8.8"))
	if err == nil {
		t.Fatal("expected a connection error")
	}
	if strings.Contains(err.Error(), "leaky-key-123") || strings.Contains(err.Error(), "api-key") {
		t.Errorf("the key leaked into the error: %v", err)
	}
	if errors.Is(err, geoip.ErrNotFound) {
		t.Error("a connection error is not 'not found'")
	}
}

func TestContextCancellationReachesTheRequest(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-release }))
	t.Cleanup(func() { close(release); srv.Close() })

	d, _ := geoip.NewIPAPI(geoip.IPAPIConfig{Key: "k", URL: srv.URL})
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	_, err := d.Locate(ctx, mustAddr(t, "8.8.8.8"))
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v, want context.DeadlineExceeded", err)
	}
	if strings.Contains(err.Error(), "key=") {
		t.Errorf("the key leaked: %v", err)
	}
}

func TestClientTimeoutOption(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-release }))
	t.Cleanup(func() { close(release); srv.Close() })

	d, err := geoip.NewIPInfo(geoip.IPInfoConfig{URL: srv.URL}, geoip.WithTimeout(60*time.Millisecond), geoip.WithConnectTimeout(time.Second))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.Locate(context.Background(), mustAddr(t, "8.8.8.8")); err == nil {
		t.Fatal("expected a timeout")
	}
}

func TestWithHTTPClientAndBaseURL(t *testing.T) {
	srv, last := serve(t, 200, `{"country":"US"}`)

	var used atomic.Bool
	client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		used.Store(true)

		return http.DefaultTransport.RoundTrip(r)
	})}

	d, err := geoip.NewIPInfo(geoip.IPInfoConfig{}, geoip.WithHTTPClient(client), geoip.WithBaseURL(srv.URL), nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.Locate(context.Background(), mustAddr(t, "8.8.8.8")); err != nil {
		t.Fatal(err)
	}
	if !used.Load() || last().Path != "/8.8.8.8/json" {
		t.Errorf("custom client used = %v, path = %q", used.Load(), last().Path)
	}
}

func TestNegativeTimeoutsAreRejected(t *testing.T) {
	for _, opt := range []geoip.HTTPOption{geoip.WithTimeout(-time.Second), geoip.WithConnectTimeout(-time.Second)} {
		if _, err := geoip.NewIPInfo(geoip.IPInfoConfig{}, opt); !errors.Is(err, geoip.ErrInvalidConfig) {
			t.Errorf("err = %v, want ErrInvalidConfig", err)
		}
	}
}

func TestDriversWorkInAChain(t *testing.T) {
	down, _ := serve(t, 503, `down`)
	up, _ := serve(t, 200, `{"status":"success","countryCode":"SE","country":"Sweden","city":"Linkoping","query":"89.160.20.128"}`)

	first, _ := geoip.NewIPInfo(geoip.IPInfoConfig{URL: down.URL})
	second, _ := geoip.NewIPAPI(geoip.IPAPIConfig{URL: up.URL})
	client := newClient(t, geoip.Config{Drivers: []geoip.Driver{first, second}, Cache: geoip.NewMemoryCache(0)})

	loc, err := client.Locate(context.Background(), "89.160.20.128")
	if err != nil {
		t.Fatal(err)
	}
	if loc.Driver != "ip_api" || loc.Country != "Sweden" || loc.Currency != "SEK" {
		t.Fatalf("unexpected %+v", loc)
	}
}

func TestDatabaseThenAPIFallback(t *testing.T) {
	api, _ := serve(t, 200, `{"status":"success","countryCode":"US","country":"United States","query":"8.8.8.8"}`)
	db := newDatabase(t, "")
	second, _ := geoip.NewIPAPI(geoip.IPAPIConfig{URL: api.URL})
	client := newClient(t, geoip.Config{Drivers: []geoip.Driver{db, second}})

	known, err := client.Locate(context.Background(), "2.125.160.216")
	if err != nil || known.Driver != "maxmind_database" || known.City != "Boxford" {
		t.Fatalf("database hit: %+v, %v", known, err)
	}
	fallback, err := client.Locate(context.Background(), "8.8.8.8")
	if err != nil || fallback.Driver != "ip_api" {
		t.Fatalf("fallback: %+v, %v", fallback, err)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
