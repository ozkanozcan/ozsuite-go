package geocoder_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"testing"

	"github.com/ozkanozcan/ozsuite-go/geocoder"
)

// fake is a server that answers by path and records the requests.
type fake struct {
	*httptest.Server
	mu       sync.Mutex
	requests []*http.Request
	headers  []http.Header
}

func newFake(t *testing.T, handler func(w http.ResponseWriter, r *http.Request)) *fake {
	t.Helper()
	f := &fake{}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		f.mu.Lock()
		f.requests = append(f.requests, r)
		f.headers = append(f.headers, r.Header.Clone())
		f.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		handler(w, r)
	}))
	t.Cleanup(f.Close)

	return f
}

func jsonBody(body string) func(http.ResponseWriter, *http.Request) {
	return func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, body) }
}

func (f *fake) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()

	return len(f.requests)
}

func (f *fake) last() (url.Values, http.Header, string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	r := f.requests[len(f.requests)-1]

	return r.URL.Query(), f.headers[len(f.headers)-1], r.URL.Path
}

// stub is an in-process provider.
type stub struct {
	name  string
	count int
	n     int
	err   error
	mu    sync.Mutex
	seen  []geocoder.GeocodeQuery
}

func (s *stub) Name() string { return s.name }

func (s *stub) respond(label string) ([]geocoder.Address, error) {
	s.mu.Lock()
	s.count++
	s.mu.Unlock()
	if s.err != nil {
		return nil, s.err
	}
	out := make([]geocoder.Address, s.n)
	for i := range out {
		out[i] = geocoder.Address{ProvidedBy: s.name, Locality: label}
		c, _ := geocoder.NewCoordinates(10+float64(i), 20)
		out[i].Coordinates = &c
	}

	return out, nil
}

func (s *stub) Geocode(_ context.Context, q geocoder.GeocodeQuery) ([]geocoder.Address, error) {
	s.mu.Lock()
	s.seen = append(s.seen, q)
	s.mu.Unlock()

	return s.respond(q.Text)
}

func (s *stub) Reverse(context.Context, geocoder.ReverseQuery) ([]geocoder.Address, error) {
	return s.respond("reverse")
}

func (s *stub) calls() int {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.count
}

// must returns v or panics: a test setup error fails the test run loudly.
func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}

	return v
}
