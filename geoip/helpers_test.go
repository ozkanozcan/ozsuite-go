package geoip_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"sync"
	"testing"

	"github.com/ozkanozcan/ozsuite-go/geoip"
)

const testDatabase = "testdata/GeoIP2-City-Test.mmdb"

// fakeDriver answers from a function and counts its calls.
type fakeDriver struct {
	name string
	fn   func(ctx context.Context, ip netip.Addr) (geoip.Location, error)

	mu    sync.Mutex
	calls int
}

func (f *fakeDriver) Name() string { return f.name }

func (f *fakeDriver) Locate(ctx context.Context, ip netip.Addr) (geoip.Location, error) {
	f.mu.Lock()
	f.calls++
	f.mu.Unlock()

	return f.fn(ctx, ip)
}

func (f *fakeDriver) Calls() int {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.calls
}

func answers(name string, loc geoip.Location) *fakeDriver {
	return &fakeDriver{name: name, fn: func(context.Context, netip.Addr) (geoip.Location, error) { return loc, nil }}
}

func fails(name string, err error) *fakeDriver {
	return &fakeDriver{name: name, fn: func(context.Context, netip.Addr) (geoip.Location, error) { return geoip.Location{}, err }}
}

// recorded is one request seen by a test server.
type recorded struct {
	Method string
	Path   string
	Query  string
	Header http.Header
	User   string
	Pass   string
}

// serve starts a test server answering every request with status and body
// and returns the server and a function that returns the last request.
func serve(t *testing.T, status int, body string) (*httptest.Server, func() recorded) {
	t.Helper()

	var mu sync.Mutex
	var last recorded

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, pass, _ := r.BasicAuth()
		mu.Lock()
		last = recorded{Method: r.Method, Path: r.URL.Path, Query: r.URL.RawQuery, Header: r.Header.Clone(), User: user, Pass: pass}
		mu.Unlock()

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)

	return srv, func() recorded {
		mu.Lock()
		defer mu.Unlock()

		return last
	}
}

func mustAddr(t *testing.T, s string) netip.Addr {
	t.Helper()

	addr, err := netip.ParseAddr(s)
	if err != nil {
		t.Fatal(err)
	}

	return addr
}

func isPermanent(err error) bool {
	var p interface{ Permanent() bool }

	return errors.As(err, &p) && p.Permanent()
}
