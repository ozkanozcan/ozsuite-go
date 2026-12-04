package geocoder_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/ozkanozcan/ozsuite-go/laravelgo/geocoder"
)

const (
	nominatimBody = `[{"place_id":1,"lat":"39.925","lon":"32.836","display_name":"Anitkabir, Ankara",
"address":{"road":"Akdeniz Caddesi","city":"Ankara","country":"Turkiye","country_code":"tr"}}]`
	reverseBody = `{"place_id":3,"lat":"-33.86","lon":"-151.2","display_name":"Pacific","address":{"country":"Nowhere","country_code":"nw"}}`
	secret      = "google-secret-key-1"
)

// server answers Nominatim style requests and counts them.
func server(t *testing.T, status int) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var n atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		n.Add(1)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		if strings.HasSuffix(r.URL.Path, "/reverse") {
			_, _ = io.WriteString(w, reverseBody)

			return
		}
		_, _ = io.WriteString(w, nominatimBody)
	}))
	t.Cleanup(srv.Close)

	return srv, &n
}

func routes(route *routing.Router, _ *config.Config) {
	route.Get("/geocode", func(r *web.Request) *web.Response {
		res, err := geocoder.Geocode(r, r.URL.Query().Get("q"))
		if err != nil {
			out := web.Text(err.Error())
			out.Status = http.StatusBadGateway

			return out
		}
		j, _ := res.JSON()

		return web.Text(j)
	})
}

func app(t *testing.T, vars map[string]string, configure ...func(*geocoder.Config)) *laraveltest.Client {
	t.Helper()
	base := map[string]string{"GEOCODER_PROVIDERS": "nominatim", "NOMINATIM_USER_AGENT": "Test/1.0", "NOMINATIM_MIN_INTERVAL_MS": "-1"}
	for k, v := range vars {
		base[k] = v
	}

	return laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{geocoder.New(configure...)},
		Routes:   laravel.Routes{Bare: routes},
	}, laraveltest.Env(base))
}

func TestRegisterDefaults(t *testing.T) {
	pkg := geocoder.New()
	if pkg.Config().Providers != nil || pkg.Geocoder() != nil {
		t.Error("an unregistered package has no config and no service")
	}
	_ = laraveltest.New(t, laravel.Options{Packages: []laravel.Package{pkg}}, laraveltest.Env(map[string]string{}))

	cfg := pkg.Config()
	if strings.Join(cfg.Providers, ",") != "google_maps,geo_plugin" || !cfg.Cache || cfg.CacheStore != "" || cfg.CacheTTL != 9999999*time.Second ||
		cfg.Limit != 5 || cfg.Locale != "" || cfg.GoogleMapsRegion != "us" || cfg.NominatimURL != "https://nominatim.openstreetmap.org" ||
		cfg.NominatimMinInterval != time.Second || cfg.MapboxURL != "https://api.mapbox.com" || cfg.OpenCageURL != "https://api.opencagedata.com" ||
		cfg.HereGeocodeURL != "https://geocode.search.hereapi.com" || cfg.HereReverseURL != "https://revgeocode.search.hereapi.com" ||
		cfg.BingMapsURL != "https://dev.virtualearth.net" || cfg.GeoPluginURL != "http://www.geoplugin.net/json.gp" || cfg.GoogleMapsAPIKey != "" {
		t.Errorf("config = %+v", cfg)
	}
	g := pkg.Geocoder()
	if g.Name() != "chain" || strings.Join(g.ProviderNames(), ",") != "chain,google_maps,geo_plugin" {
		t.Errorf("providers = %v", g.ProviderNames())
	}
}

func TestRegisterReadsTheEnvironmentAndHidesSecrets(t *testing.T) {
	pkg := geocoder.New()
	_ = laraveltest.New(t, laravel.Options{Packages: []laravel.Package{pkg}}, laraveltest.Env(map[string]string{
		"GEOCODER_PROVIDERS": " Mapbox, nominatim ,mapbox,, here", "NOMINATIM_USER_AGENT": "T/1", "GEOCODER_CACHE": "false", "GEOCODER_CACHE_DURATION": "60",
		"GEOCODER_LIMIT": "3", "GEOCODER_LOCALE": "tr", "GOOGLE_MAPS_API_KEY": secret, "MAPBOX_ACCESS_TOKEN": "mapbox-token-xyz",
		"HERE_API_KEY": "here-key-1", "GEOCODER_TIMEOUT": "7",
	}))
	cfg := pkg.Config()

	if cfg.Cache || cfg.CacheTTL != time.Minute || cfg.Limit != 3 || cfg.Locale != "tr" || cfg.Timeout != 7*time.Second {
		t.Errorf("config = %+v", cfg)
	}
	g := pkg.Geocoder()
	if strings.Join(g.ProviderNames(), ",") != "chain,mapbox,nominatim,here" || g.Limit() != 3 || g.Locale() != "tr" {
		t.Errorf("service = %v %d %s", g.ProviderNames(), g.Limit(), g.Locale())
	}
	for _, text := range []string{cfg.String(), cfg.GoString()} {
		for _, s := range []string{secret, "mapbox-token-xyz", "here-key-1"} {
			if strings.Contains(text, s) {
				t.Errorf("%q leaks a secret", text)
			}
		}
	}
}

func TestGeocodeThroughARequest(t *testing.T) {
	srv, n := server(t, 200)
	c := app(t, map[string]string{"NOMINATIM_URL": srv.URL})

	res := c.Get("/geocode?q=Anitkabir")
	res.AssertOK().AssertSee("Anitkabir, Ankara")
	if n.Load() != 1 {
		t.Errorf("requests = %d", n.Load())
	}
}

func TestResultsAreCachedInTheApplicationCache(t *testing.T) {
	srv, n := server(t, 200)
	c := app(t, map[string]string{"NOMINATIM_URL": srv.URL})

	for range 3 {
		c.Get("/geocode?q=Anitkabir").AssertOK()
	}
	if n.Load() != 1 {
		t.Errorf("requests = %d, want 1", n.Load())
	}
}

func TestCachingCanBeTurnedOff(t *testing.T) {
	srv, n := server(t, 200)
	c := app(t, map[string]string{"NOMINATIM_URL": srv.URL, "GEOCODER_CACHE": "false"})

	for range 2 {
		c.Get("/geocode?q=Anitkabir").AssertOK()
	}
	if n.Load() != 2 {
		t.Errorf("requests = %d, want 2", n.Load())
	}
}

func TestAStoreThatIsNotDefinedOnlyDisablesCaching(t *testing.T) {
	srv, n := server(t, 200)
	c := app(t, map[string]string{"NOMINATIM_URL": srv.URL, "GEOCODER_CACHE_STORE": "nowhere"})

	for range 2 {
		c.Get("/geocode?q=Anitkabir").AssertOK().AssertSee("Anitkabir, Ankara")
	}
	if n.Load() != 2 {
		t.Errorf("requests = %d, want 2", n.Load())
	}
}

func TestAChainFallsBackWhenTheFirstProviderHasNoKey(t *testing.T) {
	srv, _ := server(t, 200)
	c := app(t, map[string]string{"GEOCODER_PROVIDERS": "google_maps,nominatim", "NOMINATIM_URL": srv.URL})

	c.Get("/geocode?q=Anitkabir").AssertOK().AssertSee("nominatim")
}

func TestUsingAndTheServiceFromTheContext(t *testing.T) {
	srv, _ := server(t, 200)
	c := app(t, map[string]string{"GEOCODER_PROVIDERS": "google_maps,nominatim", "NOMINATIM_URL": srv.URL})

	g := geocoder.From(c.Context())
	if g.Name() != "chain" {
		t.Errorf("name = %s", g.Name())
	}
	one, err := g.Using("nominatim")
	if err != nil || one.Name() != "nominatim" {
		t.Fatalf("using = %v, %v", one, err)
	}
	if _, err := g.Using("nope"); !errors.Is(err, geocoder.ErrProviderNotFound) {
		t.Errorf("err = %v", err)
	}
	res, err := one.WithoutCache().Geocode(c.Context(), "Anitkabir")
	if err != nil || len(res) != 1 || res[0].Locality != "Ankara" {
		t.Errorf("res = %v, %v", res, err)
	}
	rev, err := geocoder.Reverse(c.Context(), 39.9, 32.8)
	if err != nil || len(rev) != 1 {
		t.Errorf("rev = %v, %v", rev, err)
	}
}

func TestExtraProvidersAndAStoreAreUsed(t *testing.T) {
	mem := geocoder.NewMemoryCache(10)
	pkg := geocoder.New(func(c *geocoder.Config) {
		c.Store = mem
		c.ExtraProviders = []geocoder.Provider{custom{}}
	})
	_ = laraveltest.New(t, laravel.Options{Packages: []laravel.Package{pkg}}, laraveltest.Env(map[string]string{
		"GEOCODER_PROVIDERS": "nominatim", "NOMINATIM_USER_AGENT": "T/1",
	}))
	g := pkg.Geocoder()
	if strings.Join(g.ProviderNames(), ",") != "nominatim,custom" {
		t.Fatalf("providers = %v", g.ProviderNames())
	}
	own, _ := g.Using("custom")
	if _, err := own.Geocode(t.Context(), "x"); err != nil {
		t.Fatal(err)
	}
	if mem.Len() != 1 {
		t.Errorf("the configured store holds %d entries", mem.Len())
	}
}

type custom struct{}

func (custom) Name() string { return "custom" }

func (custom) Geocode(context.Context, geocoder.GeocodeQuery) ([]geocoder.Address, error) {
	return []geocoder.Address{{ProvidedBy: "custom", Locality: "X"}}, nil
}

func (custom) Reverse(context.Context, geocoder.ReverseQuery) ([]geocoder.Address, error) {
	return nil, nil
}

func TestCommandsPrintResults(t *testing.T) {
	srv, _ := server(t, 200)
	c := app(t, map[string]string{"NOMINATIM_URL": srv.URL})

	c.Command("geocoder:geocode Anitkabir").AssertSuccessful().
		AssertOutputContains("Anitkabir, Ankara").AssertOutputContains("39.925, 32.836").AssertOutputContains("via nominatim")
	c.Command("geocoder:geocode Anitkabir --format=wkt").AssertSuccessful().AssertOutputContains("POINT(32.836 39.925)")
	c.Command("geocoder:geocode Anitkabir --provider=nominatim --limit=1 --locale=tr").AssertSuccessful()
}

func TestTheReverseCommandTakesNegativeCoordinates(t *testing.T) {
	srv, _ := server(t, 200)
	c := app(t, map[string]string{"NOMINATIM_URL": srv.URL})

	c.Command("geocoder:reverse -- -33.86 -151.2").AssertSuccessful().AssertOutputContains("Pacific")
	c.Command("geocoder:reverse 39.9 32.8").AssertSuccessful()
}

func TestTheCommandsRejectBadInput(t *testing.T) {
	srv, _ := server(t, 200)
	c := app(t, map[string]string{"NOMINATIM_URL": srv.URL})

	c.Command("geocoder:geocode Anitkabir --format=csv").AssertFailed().AssertErrorOutputContains("invalid")
	c.Command("geocoder:geocode Anitkabir --provider=nope").AssertFailed().AssertErrorOutputContains("nope")
	c.Command("geocoder:reverse 95 10").AssertFailed().AssertErrorOutputContains("latitude")
	c.Command("geocoder:reverse abc def").AssertFailed().AssertErrorOutputContains("numbers")
}

func TestAFailingProviderFailsTheCommandWithoutLeakingTheKey(t *testing.T) {
	srv, _ := server(t, 401)
	c := app(t, map[string]string{"GEOCODER_PROVIDERS": "opencage", "OPENCAGE_URL": srv.URL, "OPENCAGE_API_KEY": secret})

	res := c.Command("geocoder:geocode Ankara").AssertFailed().AssertErrorOutputContains("401")
	res.AssertOutputMissing(secret).AssertErrorOutputMissing(secret)
}
