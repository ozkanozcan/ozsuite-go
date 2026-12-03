package cloudflare_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/cache"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/ozkanozcan/ozsuite-go/laravelgo/cloudflare"
)

const cacheKey = "cloudflare.proxies"

type edge struct {
	*httptest.Server
	hits atomic.Int32
}

// newEdge serves Cloudflare's two lists, or the given status for every request.
func newEdge(t *testing.T, status int) *edge {
	t.Helper()

	e := &edge{}
	e.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		e.hits.Add(1)
		if status != 0 {
			w.WriteHeader(status)

			return
		}
		switch r.URL.Path {
		case "/ips-v4":
			_, _ = w.Write([]byte("173.245.48.0/20\n103.21.244.0/22\n"))
		case "/ips-v6":
			_, _ = w.Write([]byte("2400:cb00::/32\n"))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(e.Close)

	return e
}

func routes(route *routing.Router, _ *config.Config) {
	route.Get("/ip", func(r *web.Request) *web.Response { return web.Text(r.IP()) })
	route.Get("/remote", func(r *web.Request) *web.Response { return web.Text(r.RemoteAddr) })
	route.Get("/real", func(r *web.Request) *web.Response { return web.Text(cloudflare.IP(r)) })
	route.Get("/via", func(r *web.Request) *web.Response {
		header := r.Header.Get("CF-Connecting-IP")
		if header == "" {
			header = "none"
		}

		return web.Text(strings.Join([]string{boolText(cloudflare.BehindCloudflare(r)), header}, "|"))
	})
}

func boolText(b bool) string {
	if b {
		return "true"
	}

	return "false"
}

func app(t *testing.T, e *edge, env map[string]string, configure ...func(*cloudflare.Config)) *laraveltest.Client {
	t.Helper()
	vars := map[string]string{"LARAVEL_CLOUDFLARE_URL": e.URL}
	for k, v := range env {
		vars[k] = v
	}

	return laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{cloudflare.New(configure...)},
		Routes:   laravel.Routes{Bare: routes},
	}, laraveltest.Env(vars))
}

func TestConfigDefaults(t *testing.T) {
	pkg := cloudflare.New()
	laraveltest.New(t, laravel.Options{Packages: []laravel.Package{pkg}})

	svc := pkg.Service()
	if svc == nil || !svc.Enabled() || svc.CacheKey() != cacheKey {
		t.Fatalf("service = %+v", svc)
	}
	cfg := svc.Client().Config()
	if cfg.URL != "https://www.cloudflare.com" || cfg.IPv4Path != "ips-v4" || cfg.IPv6Path != "ips-v6" || cfg.Timeout != 10*time.Second {
		t.Errorf("client config = %+v", cfg)
	}
}

func TestConfigFromEnvironment(t *testing.T) {
	e := newEdge(t, 0)
	pkg := cloudflare.New()
	laraveltest.New(t, laravel.Options{Packages: []laravel.Package{pkg}}, laraveltest.Env(map[string]string{
		"LARAVEL_CLOUDFLARE_ENABLED":   "false",
		"LARAVEL_CLOUDFLARE_CACHE":     "my.key",
		"LARAVEL_CLOUDFLARE_URL":       e.URL,
		"LARAVEL_CLOUDFLARE_IPV4_PATH": "v4.txt",
		"LARAVEL_CLOUDFLARE_TIMEOUT":   "3",
	}))

	svc := pkg.Service()
	if svc.Enabled() || svc.CacheKey() != "my.key" {
		t.Errorf("enabled = %v, key = %q", svc.Enabled(), svc.CacheKey())
	}
	cfg := svc.Client().Config()
	if cfg.URL != e.URL || cfg.IPv4Path != "v4.txt" || cfg.Timeout != 3*time.Second {
		t.Errorf("client config = %+v", cfg)
	}
}

func TestInvalidSettingsStopTheApplication(t *testing.T) {
	for name, tc := range map[string]struct {
		env       map[string]string
		configure func(*cloudflare.Config)
	}{
		"bad proxies": {env: map[string]string{"LARAVEL_CLOUDFLARE_PROXIES": "10.0.0.0/8,nope"}},
		"bad url":     {env: map[string]string{"LARAVEL_CLOUDFLARE_URL": "ftp://x"}},
		"empty cache": {configure: func(c *cloudflare.Config) { c.Cache = "" }},
		"bad ttl":     {configure: func(c *cloudflare.Config) { c.CacheTTL = 0 }},
	} {
		t.Run(name, func(t *testing.T) {
			var configure []func(*cloudflare.Config)
			if tc.configure != nil {
				configure = append(configure, tc.configure)
			}
			_, err := laravel.New(laravel.Options{
				Packages: []laravel.Package{cloudflare.New(configure...)},
				Env:      config.NewEnv(tc.env),
			})
			if !errors.Is(err, cloudflare.ErrInvalidConfig) && !errors.Is(err, cloudflare.ErrInvalidRange) {
				t.Fatalf("err = %v", err)
			}
		})
	}
}

func TestReloadStoresProxiesAndViewListsThem(t *testing.T) {
	e := newEdge(t, 0)
	c := app(t, e, nil)

	c.Command("cloudflare:view").AssertSuccessful()

	c.Command("cloudflare:reload").AssertSuccessful().AssertErrorOutputContains("Cloudflare's IP blocks have been reloaded.")

	got, ok, err := cache.Get[[]string](c.Context(), cacheKey)
	if err != nil || !ok || !slices.Equal(got, []string{"173.245.48.0/20", "103.21.244.0/22", "2400:cb00::/32"}) {
		t.Fatalf("cache = %v %v %v", got, ok, err)
	}

	c.Command("cloudflare:view").AssertSuccessful().
		AssertOutputContains("Address").
		AssertOutputContains("173.245.48.0/20").
		AssertOutputContains("2400:cb00::/32")
}

func TestReloadDoesNothingWhenDisabled(t *testing.T) {
	e := newEdge(t, 0)
	c := app(t, e, map[string]string{"LARAVEL_CLOUDFLARE_ENABLED": "false"})

	c.Command("cloudflare:reload").AssertSuccessful().AssertNoOutput()

	if e.hits.Load() != 0 {
		t.Errorf("Cloudflare was called %d times", e.hits.Load())
	}
}

func TestReloadFailsWhenCloudflareIsDown(t *testing.T) {
	e := newEdge(t, http.StatusServiceUnavailable)
	c := app(t, e, nil)

	c.Command("cloudflare:reload").AssertFailed().AssertErrorOutputContains("could not reload Cloudflare's IP blocks")
}

func TestCustomLoaderReplacesTheCloudflareRequest(t *testing.T) {
	e := newEdge(t, 0)
	c := app(t, e, nil, func(cfg *cloudflare.Config) {
		cfg.GetProxies = func(context.Context) ([]string, error) { return []string{"9.9.9.0/24"}, nil }
	})

	c.Command("cloudflare:reload").AssertSuccessful()
	c.Command("cloudflare:view").AssertOutputContains("9.9.9.0/24").AssertOutputMissing("173.245.48.0/20")

	if e.hits.Load() != 0 {
		t.Errorf("Cloudflare was called %d times", e.hits.Load())
	}
}

func TestLoaderReturningGarbageIsNotCached(t *testing.T) {
	e := newEdge(t, 0)
	c := app(t, e, nil, func(cfg *cloudflare.Config) {
		cfg.GetProxies = func(context.Context) ([]string, error) { return []string{"nope"}, nil }
	})

	c.Command("cloudflare:reload").AssertFailed()

	if _, ok, _ := cache.Get[[]string](c.Context(), cacheKey); ok {
		t.Error("a list that does not parse must not be cached")
	}
}

func TestServiceRangesLoadAndCacheOnAMiss(t *testing.T) {
	e := newEdge(t, 0)
	c := app(t, e, map[string]string{"LARAVEL_CLOUDFLARE_PROXIES": "10.0.0.0/8"})
	svc := cloudflare.From(c.Context())

	ranges := svc.Ranges(c.Context())

	for in, want := range map[string]bool{"173.245.48.1": true, "10.9.9.9": true, "198.51.100.1": false} {
		if got := ranges.Contains(mustAddr(t, in)); got != want {
			t.Errorf("Contains(%s) = %v, want %v", in, got, want)
		}
	}
	if cached, ok, _ := svc.Cached(c.Context()); !ok || len(cached) != 3 {
		t.Errorf("cached = %v %v", cached, ok)
	}
}

func TestBundledRangesAreTheFallbackAndAreNotCached(t *testing.T) {
	e := newEdge(t, http.StatusInternalServerError)
	c := app(t, e, nil)
	svc := cloudflare.From(c.Context())

	ranges := svc.Ranges(c.Context())

	if !ranges.Contains(mustAddr(t, "104.16.0.1")) || ranges.Contains(mustAddr(t, "8.8.8.8")) {
		t.Errorf("ranges = %v", ranges.Strings())
	}
	if _, ok, _ := svc.Cached(c.Context()); ok {
		t.Error("the fallback must not be cached")
	}
}

func TestMiddlewareReplacesTheAddressForACloudflarePeer(t *testing.T) {
	e := newEdge(t, 0)
	c := app(t, e, map[string]string{"LARAVEL_CLOUDFLARE_REPLACE_IP": "true"}).
		WithIP("173.245.48.10").WithHeader("CF-Connecting-IP", "203.0.113.9")

	c.Get("/real").AssertOK().AssertSee("203.0.113.9")
	c.Get("/remote").AssertSee("203.0.113.9:")
	c.Get("/via").AssertSee("true|203.0.113.9")
	// The kernel computed Request.IP before the middleware ran.
	c.Get("/ip").AssertSee("173.245.48.10")
}

func TestForgedHeaderFromAnotherPeerIsIgnoredAndRemoved(t *testing.T) {
	e := newEdge(t, 0)
	c := app(t, e, map[string]string{"LARAVEL_CLOUDFLARE_REPLACE_IP": "true"}).
		WithIP("198.51.100.7").WithHeader("CF-Connecting-IP", "203.0.113.9")

	c.Get("/real").AssertSee("198.51.100.7").AssertDontSee("203.0.113.9")
	c.Get("/via").AssertSee("false|none")
}

func TestCloudflarePeerWithoutAValidHeaderKeepsItsAddress(t *testing.T) {
	e := newEdge(t, 0)
	c := app(t, e, map[string]string{"LARAVEL_CLOUDFLARE_REPLACE_IP": "true"}).WithIP("173.245.48.10")

	c.Get("/real").AssertSee("173.245.48.10")
	c.WithHeader("CF-Connecting-IP", "garbage").Get("/real").AssertSee("173.245.48.10")
}

func TestYourOwnProxyInFrontOfTheAppIsTrustedToo(t *testing.T) {
	e := newEdge(t, 0)
	c := app(t, e, map[string]string{"LARAVEL_CLOUDFLARE_REPLACE_IP": "true", "LARAVEL_CLOUDFLARE_PROXIES": "10.0.0.0/8"}).
		WithIP("10.0.0.5").WithHeader("CF-Connecting-IP", "203.0.113.9")

	c.Get("/real").AssertSee("203.0.113.9")
}

func TestMiddlewareIsNotInstalledWithoutReplaceIP(t *testing.T) {
	e := newEdge(t, 0)
	c := app(t, e, nil).WithIP("173.245.48.10").WithHeader("CF-Connecting-IP", "203.0.113.9")

	c.Get("/real").AssertSee("173.245.48.10")

	if e.hits.Load() != 0 {
		t.Errorf("Cloudflare was called %d times", e.hits.Load())
	}
}

func TestDisabledPassesEverythingThrough(t *testing.T) {
	e := newEdge(t, 0)
	c := app(t, e, map[string]string{"LARAVEL_CLOUDFLARE_REPLACE_IP": "true", "LARAVEL_CLOUDFLARE_ENABLED": "false"}).
		WithIP("173.245.48.10").WithHeader("CF-Connecting-IP", "203.0.113.9")

	c.Get("/real").AssertSee("173.245.48.10")
}

func TestOwnMiddlewareReadsTheAddressWithoutReplacingRemoteAddr(t *testing.T) {
	e := newEdge(t, 0)
	pkg := cloudflare.New()
	c := laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{pkg},
		Routes:   laravel.Routes{Bare: routes},
		Middleware: func(m *laravel.Middleware, _ *config.Config) {
			m.Global.Append(cloudflare.Middleware{Service: pkg.Service()})
		},
	}, laraveltest.Env(map[string]string{"LARAVEL_CLOUDFLARE_URL": e.URL})).
		WithIP("173.245.48.10").WithHeader("CF-Connecting-IP", "203.0.113.9")

	c.Get("/real").AssertSee("203.0.113.9")
	c.Get("/remote").AssertSee("173.245.48.10:")
}

func TestTrustProxiesMakesTheKernelBelieveXForwardedForFromCloudflare(t *testing.T) {
	e := newEdge(t, 0)
	c := app(t, e, map[string]string{"LARAVEL_CLOUDFLARE_TRUST_PROXIES": "true"})

	c.WithIP("173.245.48.10").WithHeader("X-Forwarded-For", "203.0.113.9").Get("/ip").AssertSee("203.0.113.9")
	c.WithIP("198.51.100.7").WithHeader("X-Forwarded-For", "203.0.113.9").Get("/ip").AssertSee("198.51.100.7")
}

func TestSchedulerHook(t *testing.T) {
	e := newEdge(t, 0)

	app(t, e, map[string]string{"LARAVEL_CLOUDFLARE_SCHEDULE": "true"}).
		Command("schedule:list").AssertSuccessful().AssertOutputContains("cloudflare:reload")
	app(t, e, nil).
		Command("schedule:list").AssertOutputMissing("cloudflare:reload")
}

func TestRegisterTwiceIsSafe(t *testing.T) {
	e := newEdge(t, 0)
	pkg := cloudflare.New()
	for range 2 {
		laraveltest.New(t, laravel.Options{Packages: []laravel.Package{pkg}}, laraveltest.Env(map[string]string{"LARAVEL_CLOUDFLARE_URL": e.URL, "LARAVEL_CLOUDFLARE_REPLACE_IP": "true"}))
	}
	if pkg.Service() == nil {
		t.Fatal("service missing")
	}
}

func TestRealIPForStandardHandlers(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.RemoteAddr = "198.51.100.7:1"

	if got := cloudflare.RealIP(request); got != "198.51.100.7" {
		t.Errorf("RealIP = %q", got)
	}
}
