package geoip_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/ozkanozcan/ozsuite-go/laravelgo/geoip"
)

const testDatabase = "testdata/GeoIP2-City-Test.mmdb"

// fake is a web service that answers every request the same way and records
// what it was asked.
type fake struct {
	*httptest.Server
	mu    sync.Mutex
	paths []string
	auth  []string
}

func newFake(t *testing.T, status int, body string) *fake {
	t.Helper()

	f := &fake{}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)

		f.mu.Lock()
		f.paths = append(f.paths, r.URL.RequestURI())
		f.auth = append(f.auth, r.Header.Get("Authorization"))
		f.mu.Unlock()

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(f.Close)

	return f
}

func (f *fake) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()

	return len(f.paths)
}

func (f *fake) last() (path, auth string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.paths) == 0 {
		return "", ""
	}

	return f.paths[len(f.paths)-1], f.auth[len(f.auth)-1]
}

// routes registers the test endpoints: /locate answers geoip.Locate and /try
// answers geoip.TryLocate.
func routes(route *routing.Router, _ *config.Config) {
	route.Get("/locate", func(r *web.Request) *web.Response { return web.JSON(geoip.Locate(r)) })
	route.Get("/try", func(r *web.Request) *web.Response {
		loc, err := geoip.TryLocate(r)
		if err != nil {
			res := web.JSON(map[string]string{"error": err.Error()})
			res.Status = http.StatusBadGateway

			return res
		}

		return web.JSON(loc)
	})
}

func options(configure ...func(*geoip.Config)) laravel.Options {
	return laravel.Options{
		Packages: []laravel.Package{geoip.New(configure...)},
		Routes:   laravel.Routes{Bare: routes},
	}
}

func app(t *testing.T, vars map[string]string, configure ...func(*geoip.Config)) *laraveltest.Client {
	t.Helper()

	return laraveltest.New(t, options(configure...), laraveltest.Env(vars))
}

func merge(base map[string]string, extra map[string]string) map[string]string {
	out := map[string]string{}
	for k, v := range base {
		out[k] = v
	}
	for k, v := range extra {
		out[k] = v
	}

	return out
}

func dbEnv(extra map[string]string) map[string]string {
	return merge(map[string]string{"GEOIP_DATABASE_PATH": testDatabase}, extra)
}

func newOptionsWithProxies(proxies []string, configure ...func(*geoip.Config)) laravel.Options {
	opts := options(configure...)
	opts.Middleware = func(m *laravel.Middleware, _ *config.Config) { m.Proxies = proxies }

	return opts
}

func contains(t *testing.T, haystack string, needles ...string) {
	t.Helper()

	for _, n := range needles {
		if !strings.Contains(haystack, n) {
			t.Errorf("%q does not contain %q", haystack, n)
		}
	}
}
