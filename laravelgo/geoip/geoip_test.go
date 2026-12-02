package geoip_test

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"

	"github.com/ozkanozcan/ozsuite-go/laravelgo/geoip"
)

const ipInfoBody = `{"ip":"8.8.8.8","city":"Mountain View","region":"California","country":"US","loc":"37.4056,-122.0775","postal":"94043","timezone":"America/Los_Angeles"}`

func TestRegisterDefaults(t *testing.T) {
	client := app(t, map[string]string{})

	cfg := geoip.New().Config()
	if cfg.Driver != "" {
		t.Error("the Config of an unregistered package is zero")
	}

	c := geoip.From(client.Context())
	if got := strings.Join(c.DriverNames(), ","); got != "maxmind_database" {
		t.Errorf("DriverNames = %s", got)
	}
	if d := c.DefaultLocation(); d.City != "New Haven" || d.ISOCode != "US" || d.Lat != 41.31 || d.Lon != -72.92 || !d.Default {
		t.Errorf("default location = %+v", d)
	}
}

func TestRegisterReadsTheEnvironment(t *testing.T) {
	pkg := geoip.New()
	_ = laraveltest.New(t, laravel.Options{Packages: []laravel.Package{pkg}}, laraveltest.Env(map[string]string{
		"GEOIP_DRIVER": "ipinfo", "GEOIP_FALLBACK": "ip_api, IPAPI ,maxmind, ipinfo",
		"GEOIP_DATABASE_PATH": "db/city.mmdb", "GEOIP_DATABASE_EDITION": "GeoLite2-Country", "MAXMIND_DOWNLOAD_URL": "https://dl.example.com/dbs",
		"MAXMIND_ACCOUNT_ID": "1234", "MAXMIND_LICENSE_KEY": "lic", "MAXMIND_API_URL": "https://api.example.com/city",
		"IPINFO_TOKEN": "tok", "IPINFO_URL": "https://info.example.com", "IPAPI_KEY": "ak", "IPAPI_URL": "https://pro.example.com/json",
		"IPDATA_KEY": "dk", "IPDATA_URL": "https://data.example.com", "IPGEOLOCATION_KEY": "gk", "IPGEOLOCATION_URL": "https://geo.example.com",
		"GEOIP_LOCALE": "de", "GEOIP_CACHE": "false", "GEOIP_CACHE_TTL": "60", "GEOIP_TIMEOUT": "7", "GEOIP_CONNECT_TIMEOUT": "2",
		"GEOIP_TRUST_CLOUDFLARE": "true",
		"GEOIP_DEFAULT_ISO_CODE": "TR", "GEOIP_DEFAULT_COUNTRY": "Turkey", "GEOIP_DEFAULT_CITY": "Istanbul", "GEOIP_DEFAULT_STATE": "34",
		"GEOIP_DEFAULT_STATE_NAME": "Istanbul", "GEOIP_DEFAULT_POSTAL_CODE": "34000", "GEOIP_DEFAULT_LAT": "41.0082", "GEOIP_DEFAULT_LON": "28.9784",
		"GEOIP_DEFAULT_TIMEZONE": "Europe/Istanbul", "GEOIP_DEFAULT_CONTINENT": "EU", "GEOIP_DEFAULT_CURRENCY": "TRY",
	}))

	cfg := pkg.Config()
	if cfg.Driver != "ipinfo" || strings.Join(cfg.Fallback, "|") != "ip_api|IPAPI|maxmind|ipinfo" ||
		cfg.DatabasePath != "db/city.mmdb" || cfg.DatabaseEdition != "GeoLite2-Country" || cfg.DownloadURL != "https://dl.example.com/dbs" ||
		cfg.MaxMindAccountID != "1234" || cfg.MaxMindLicenseKey != "lic" || cfg.MaxMindAPIURL != "https://api.example.com/city" ||
		cfg.IPInfoToken != "tok" || cfg.IPInfoURL != "https://info.example.com" || cfg.IPAPIKey != "ak" || cfg.IPAPIURL != "https://pro.example.com/json" ||
		cfg.IPDataKey != "dk" || cfg.IPDataURL != "https://data.example.com" || cfg.IPGeolocationKey != "gk" || cfg.IPGeolocationURL != "https://geo.example.com" ||
		cfg.Locale != "de" || cfg.Cache || cfg.CacheTTL != time.Minute || cfg.Timeout != 7*time.Second || cfg.ConnectTimeout != 2*time.Second || !cfg.TrustCloudflare {
		t.Errorf("config = %s", cfg)
	}
	want := geoip.Location{ISOCode: "TR", Country: "Turkey", City: "Istanbul", State: "34", StateName: "Istanbul", PostalCode: "34000",
		Lat: 41.0082, Lon: 28.9784, Timezone: "Europe/Istanbul", Continent: "EU", Currency: "TRY", Default: true}
	if cfg.Default != want {
		t.Errorf("default = %+v", cfg.Default)
	}

	// Aliases and duplicates collapse: ipinfo, ip_api, maxmind_database.
	if got := strings.Join(pkg.Client().DriverNames(), ","); got != "ipinfo,ip_api,maxmind_database" {
		t.Errorf("chain = %s", got)
	}
}

func TestRegisterFails(t *testing.T) {
	tests := map[string]struct {
		vars map[string]string
		want []string
	}{
		"unknown driver":       {map[string]string{"GEOIP_DRIVER": "nope"}, []string{"nope"}},
		"unknown fallback":     {map[string]string{"GEOIP_FALLBACK": "ipinfo,weird"}, []string{"weird"}},
		"maxmind api no key":   {map[string]string{"GEOIP_DRIVER": "maxmind_api", "MAXMIND_ACCOUNT_ID": "1"}, []string{"MAXMIND_ACCOUNT_ID", "MAXMIND_LICENSE_KEY"}},
		"ipdata no key":        {map[string]string{"GEOIP_DRIVER": "ipdata"}, []string{"IPDATA_KEY"}},
		"ipgeolocation no key": {map[string]string{"GEOIP_FALLBACK": "ipgeolocation"}, []string{"IPGEOLOCATION_KEY"}},
		"bad locale":           {map[string]string{"GEOIP_LOCALE": "xx"}, []string{"locale"}},
		"bad url":              {map[string]string{"GEOIP_DRIVER": "ipinfo", "IPINFO_URL": "nonsense"}, []string{"endpoint"}},
		"negative TTL":         {map[string]string{"GEOIP_CACHE_TTL": "-5"}, []string{"cache TTL"}},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := laravel.New(laravel.Options{Packages: []laravel.Package{geoip.New()}, Env: config.NewEnv(tt.vars)})
			if err == nil {
				t.Fatal("expected the application to refuse to start")
			}
			if !errors.Is(err, geoip.ErrInvalidConfig) {
				t.Errorf("error does not wrap ErrInvalidConfig: %v", err)
			}
			contains(t, err.Error(), tt.want...)
		})
	}
}

func TestRegisterFailsWithoutAnyDriver(t *testing.T) {
	_, err := laravel.New(laravel.Options{
		Packages: []laravel.Package{geoip.New(func(c *geoip.Config) { c.Driver, c.Fallback = "", nil })},
		Env:      config.NewEnv(nil),
	})
	if !errors.Is(err, geoip.ErrInvalidConfig) || !strings.Contains(err.Error(), "GEOIP_DRIVER") {
		t.Fatalf("err = %v", err)
	}
}

func TestRegisterIsRepeatable(t *testing.T) {
	pkg := geoip.New()
	if pkg.Client() != nil {
		t.Fatal("no client before Register")
	}

	for range 2 {
		client := laraveltest.New(t, laravel.Options{Packages: []laravel.Package{pkg}}, laraveltest.Env(dbEnv(nil)))
		if geoip.From(client.Context()) == nil || pkg.Client() == nil {
			t.Fatal("no client after Register")
		}
	}
}

func TestLocateWithTheLocalDatabase(t *testing.T) {
	client := app(t, dbEnv(nil))

	client.WithIP("2.125.160.216").Get("/locate").AssertOK().
		AssertJSONPath("ip", "2.125.160.216").
		AssertJSONPath("city", "Boxford").
		AssertJSONPath("iso_code", "GB").
		AssertJSONPath("country", "United Kingdom").
		AssertJSONPath("state_name", "England").
		AssertJSONPath("postal_code", "OX1").
		AssertJSONPath("timezone", "Europe/London").
		AssertJSONPath("continent", "EU").
		AssertJSONPath("currency", "GBP").
		AssertJSONPath("default", false).
		AssertJSONPath("driver", "maxmind_database")
}

func TestLocateLocale(t *testing.T) {
	client := app(t, dbEnv(map[string]string{"GEOIP_LOCALE": "de"}))
	client.WithIP("2.125.160.216").Get("/locate").AssertOK().AssertJSONPath("country", "Vereinigtes Königreich")
}

func TestLocalClientsGetTheDefaultLocation(t *testing.T) {
	client := app(t, dbEnv(nil))

	for _, ip := range []string{"127.0.0.1", "192.168.1.20", "10.0.0.7", "::1", "192.0.2.1"} {
		client.WithIP(ip).Get("/locate").AssertOK().
			AssertJSONPath("city", "New Haven").
			AssertJSONPath("default", true).
			AssertJSONPath("ip", ip)
	}
	// Not an error for TryLocate either.
	client.WithIP("127.0.0.1").Get("/try").AssertOK().AssertJSONPath("default", true)
}

func TestLocateFollowsTrustedProxies(t *testing.T) {
	headers := map[string]string{"X-Forwarded-For": "2.125.160.216"}

	// Without a trusted proxy the forwarded address is ignored: the client is the load balancer.
	untrusted := laraveltest.New(t, options(), laraveltest.Env(dbEnv(nil)))
	untrusted.WithIP("10.0.0.1").WithHeader("X-Forwarded-For", headers["X-Forwarded-For"]).Get("/locate").AssertOK().
		AssertJSONPath("default", true).AssertJSONPath("ip", "10.0.0.1")

	trusted := laraveltest.New(t, newOptionsWithProxies([]string{"10.0.0.0/8"}), laraveltest.Env(dbEnv(nil)))
	trusted.WithIP("10.0.0.1").WithHeader("X-Forwarded-For", headers["X-Forwarded-For"]).Get("/locate").AssertOK().
		AssertJSONPath("city", "Boxford").AssertJSONPath("ip", "2.125.160.216")

	// A proxy that is not on the list stays untrusted.
	other := laraveltest.New(t, newOptionsWithProxies([]string{"172.16.0.0/12"}), laraveltest.Env(dbEnv(nil)))
	other.WithIP("10.0.0.1").WithHeader("X-Forwarded-For", headers["X-Forwarded-For"]).Get("/locate").AssertOK().AssertJSONPath("default", true)
}

func TestFallbackChain(t *testing.T) {
	down := newFake(t, 503, `down`)
	up := newFake(t, 200, `{"status":"success","country":"Sweden","countryCode":"SE","city":"Linkoping","query":"89.160.20.128"}`)
	client := app(t, map[string]string{
		"GEOIP_DRIVER": "ipinfo", "GEOIP_FALLBACK": "ip_api", "IPINFO_URL": down.URL, "IPAPI_URL": up.URL + "/json",
	})

	client.WithIP("89.160.20.128").Get("/locate").AssertOK().
		AssertJSONPath("driver", "ip_api").
		AssertJSONPath("country", "Sweden").
		AssertJSONPath("currency", "SEK")
	if down.count() != 1 || up.count() != 1 {
		t.Fatalf("down=%d up=%d requests", down.count(), up.count())
	}
}

func TestEveryWebServiceDriverEndToEnd(t *testing.T) {
	tests := []struct {
		driver string
		body   string
		env    func(url string) map[string]string
		path   string
		auth   string
	}{
		{"ipinfo", ipInfoBody, func(u string) map[string]string { return map[string]string{"IPINFO_URL": u, "IPINFO_TOKEN": "tok"} }, "/8.8.8.8/json", "Bearer tok"},
		{"ip_api", `{"status":"success","countryCode":"US","country":"United States","query":"8.8.8.8"}`, func(u string) map[string]string { return map[string]string{"IPAPI_URL": u + "/json", "IPAPI_KEY": "k"} }, "/json/8.8.8.8?fields=", ""},
		{"ipdata", `{"ip":"8.8.8.8","country_code":"US","country_name":"United States"}`, func(u string) map[string]string { return map[string]string{"IPDATA_URL": u, "IPDATA_KEY": "dk"} }, "/8.8.8.8?api-key=dk", ""},
		{"ipgeolocation", `{"ip":"8.8.8.8","country_code2":"US","country_name":"United States"}`, func(u string) map[string]string {
			return map[string]string{"IPGEOLOCATION_URL": u + "/ipgeo", "IPGEOLOCATION_KEY": "gk"}
		}, "/ipgeo?apiKey=gk&ip=8.8.8.8", ""},
		{"maxmind_api", `{"country":{"iso_code":"US","names":{"en":"United States"}}}`, func(u string) map[string]string {
			return map[string]string{"MAXMIND_API_URL": u + "/city", "MAXMIND_ACCOUNT_ID": "42", "MAXMIND_LICENSE_KEY": "lic"}
		}, "/city/8.8.8.8", "Basic NDI6bGlj"},
	}
	for _, tt := range tests {
		t.Run(tt.driver, func(t *testing.T) {
			f := newFake(t, 200, tt.body)
			client := app(t, merge(map[string]string{"GEOIP_DRIVER": tt.driver}, tt.env(f.URL)))

			client.WithIP("8.8.8.8").Get("/locate").AssertOK().AssertJSONPath("driver", tt.driver).AssertJSONPath("iso_code", "US")

			path, auth := f.last()
			if !strings.HasPrefix(path, tt.path) || auth != tt.auth {
				t.Errorf("request %q auth %q, want %q / %q", path, auth, tt.path, tt.auth)
			}
		})
	}
}

func TestFailedLookupsFallBackToTheDefault(t *testing.T) {
	down := newFake(t, 500, `oops`)
	client := app(t, map[string]string{"GEOIP_DRIVER": "ipinfo", "IPINFO_URL": down.URL})

	// Locate never fails.
	client.WithIP("8.8.8.8").Get("/locate").AssertOK().AssertJSONPath("default", true).AssertJSONPath("city", "New Haven").AssertJSONPath("ip", "8.8.8.8")

	// TryLocate reports why.
	res := client.WithIP("8.8.8.8").Get("/try")
	res.AssertStatus(http.StatusBadGateway)
	contains(t, res.Body, "ipinfo", "500")
}

func TestUnknownAddressesAreNotFound(t *testing.T) {
	client := app(t, dbEnv(nil))

	res := client.WithIP("8.8.8.8").Get("/try")
	res.AssertStatus(http.StatusBadGateway)
	contains(t, res.Body, "not found")
	client.WithIP("8.8.8.8").Get("/locate").AssertOK().AssertJSONPath("default", true)
}

func TestMissingDatabaseDoesNotStopTheApplication(t *testing.T) {
	client := app(t, map[string]string{"GEOIP_DATABASE_PATH": filepath.Join(t.TempDir(), "missing.mmdb")})

	client.WithIP("2.125.160.216").Get("/locate").AssertOK().AssertJSONPath("default", true)
	res := client.WithIP("2.125.160.216").Get("/try")
	res.AssertStatus(http.StatusBadGateway)
	contains(t, res.Body, "database error", "geoip:update")
}

func TestLookupsAreCachedInTheApplicationCache(t *testing.T) {
	f := newFake(t, 200, ipInfoBody)
	vars := map[string]string{"GEOIP_DRIVER": "ipinfo", "IPINFO_URL": f.URL, "CACHE_STORE": "memory"}

	client := app(t, vars)
	first := client.WithIP("8.8.8.8").Get("/locate")
	first.AssertOK().AssertJSONPath("city", "Mountain View")
	second := client.WithIP("8.8.8.8").Get("/locate")
	second.AssertOK().AssertJSONPath("city", "Mountain View").AssertJSONPath("driver", "ipinfo")
	if f.count() != 1 {
		t.Fatalf("%d requests, want 1: the second lookup should come from the cache", f.count())
	}
	if first.Body != second.Body {
		t.Errorf("a cached location differs:\n%s\n%s", first.Body, second.Body)
	}

	// Another address is not served from the cache.
	client.WithIP("8.8.4.4").Get("/locate").AssertOK()
	if f.count() != 2 {
		t.Errorf("%d requests, want 2", f.count())
	}
}

func TestCachingCanBeTurnedOff(t *testing.T) {
	f := newFake(t, 200, ipInfoBody)
	client := app(t, map[string]string{"GEOIP_DRIVER": "ipinfo", "IPINFO_URL": f.URL, "GEOIP_CACHE": "false"})

	client.WithIP("8.8.8.8").Get("/locate").AssertOK()
	client.WithIP("8.8.8.8").Get("/locate").AssertOK()
	if f.count() != 2 {
		t.Fatalf("%d requests, want 2 without a cache", f.count())
	}
}

func TestCacheStoreOverride(t *testing.T) {
	f := newFake(t, 200, ipInfoBody)
	mem := newMemory()
	client := app(t, map[string]string{"GEOIP_DRIVER": "ipinfo", "IPINFO_URL": f.URL}, func(c *geoip.Config) { c.Store = mem })

	client.WithIP("8.8.8.8").Get("/locate").AssertOK()
	client.WithIP("8.8.8.8").Get("/locate").AssertOK()
	if f.count() != 1 || mem.Len() != 1 {
		t.Fatalf("requests = %d, cached entries = %d", f.count(), mem.Len())
	}
}

func TestCloudflareHeaders(t *testing.T) {
	f := newFake(t, 200, ipInfoBody)
	vars := map[string]string{"GEOIP_DRIVER": "ipinfo", "IPINFO_URL": f.URL}

	headers := func(c *laraveltest.Client) *laraveltest.Client {
		return c.WithIP("8.8.8.8").WithHeader("CF-IPCountry", "TR").WithHeader("CF-IPCity", "Istanbul").
			WithHeader("CF-IPLatitude", "41.0082").WithHeader("CF-IPLongitude", "28.9784").WithHeader("CF-Timezone", "Europe/Istanbul")
	}

	// Off by default: the header is a client claim and is ignored.
	headers(app(t, vars)).Get("/locate").AssertOK().AssertJSONPath("driver", "ipinfo").AssertJSONPath("city", "Mountain View")

	// Turned on: the headers answer, no driver is asked.
	before := f.count()
	headers(app(t, merge(vars, map[string]string{"GEOIP_TRUST_CLOUDFLARE": "true"}))).Get("/locate").AssertOK().
		AssertJSONPath("driver", "cloudflare").AssertJSONPath("city", "Istanbul").AssertJSONPath("iso_code", "TR").
		AssertJSONPath("currency", "TRY").AssertJSONPath("timezone", "Europe/Istanbul")
	if f.count() != before {
		t.Error("Cloudflare headers should answer without calling a driver")
	}

	// Turned on but without headers: the normal chain.
	app(t, merge(vars, map[string]string{"GEOIP_TRUST_CLOUDFLARE": "true"})).WithIP("8.8.4.4").Get("/locate").AssertOK().AssertJSONPath("driver", "ipinfo")

	// Private clients never take the headers.
	local := app(t, merge(vars, map[string]string{"GEOIP_TRUST_CLOUDFLARE": "true"})).WithIP("10.0.0.5").WithHeader("CF-IPCountry", "TR")
	local.Get("/locate").AssertOK().AssertJSONPath("default", true)
}

type fixedDriver struct{ name string }

func (d fixedDriver) Name() string { return d.name }
func (d fixedDriver) Locate(_ context.Context, ip netip.Addr) (geoip.Location, error) {
	return geoip.Location{IP: ip.String(), ISOCode: "NL", Country: "Netherlands", City: "Amsterdam"}, nil
}

func TestConfigureFunctionsOverrideTheEnvironment(t *testing.T) {
	client := app(t, dbEnv(nil), func(c *geoip.Config) {
		c.Fallback = []string{"ipinfo"}
		c.Drivers = append(c.Drivers, nil, fixedDriver{name: "custom"})
		c.Default.City = "Ankara"
	}, nil, func(c *geoip.Config) { c.Default.Country = "Turkey" })

	if got := strings.Join(geoip.From(client.Context()).DriverNames(), ","); got != "maxmind_database,ipinfo,custom" {
		t.Fatalf("chain = %s", got)
	}
	client.WithIP("127.0.0.1").Get("/locate").AssertOK().AssertJSONPath("city", "Ankara").AssertJSONPath("country", "Turkey")
}

func TestCustomDriverCanBeTheOnlyOne(t *testing.T) {
	client := app(t, map[string]string{}, func(c *geoip.Config) {
		c.Driver, c.Fallback = "", nil
		c.Drivers = []geoip.Driver{fixedDriver{name: "custom"}}
	})
	client.WithIP("8.8.8.8").Get("/locate").AssertOK().AssertJSONPath("driver", "custom").AssertJSONPath("city", "Amsterdam")
}

func TestFromAnswersLookupsOutsideRequests(t *testing.T) {
	f := newFake(t, 200, ipInfoBody)
	client := app(t, map[string]string{"GEOIP_DRIVER": "ipinfo", "IPINFO_URL": f.URL})
	ctx := client.Context()

	loc, err := geoip.From(ctx).Locate(ctx, "8.8.8.8")
	if err != nil || loc.City != "Mountain View" {
		t.Fatalf("Locate = %+v, %v", loc, err)
	}
	if _, err := geoip.From(ctx).Locate(ctx, "not-an-ip"); !errors.Is(err, geoip.ErrInvalidIP) {
		t.Errorf("err = %v, want ErrInvalidIP", err)
	}
	if got := geoip.From(ctx).LocateOrDefault(ctx, "10.1.1.1"); !got.Default {
		t.Errorf("LocateOrDefault = %+v", got)
	}

	// A context that is canceled stops the lookup.
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := geoip.From(ctx).Locate(canceled, "8.8.4.4"); !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v, want context.Canceled", err)
	}
}

func TestConfigStringRedactsSecrets(t *testing.T) {
	cfg := geoip.Config{MaxMindLicenseKey: "lic-secret", IPInfoToken: "tok-secret", IPAPIKey: "ak-secret", IPDataKey: "dk-secret", IPGeolocationKey: "gk-secret", Driver: "ipinfo"}
	for _, out := range []string{cfg.String(), fmt.Sprintf("%v", cfg), fmt.Sprintf("%+v", cfg), fmt.Sprintf("%#v", cfg)} {
		if strings.Contains(out, "secret") {
			t.Errorf("a secret leaked: %s", out)
		}
		contains(t, out, "<redacted>", "ipinfo")
	}
	if !strings.Contains(geoip.Config{}.String(), "<unset>") {
		t.Error("empty secrets should print as <unset>")
	}
}

// downloadServer serves a tar.gz with the test database for geoip:update.
func downloadServer(t *testing.T, status int) (*httptest.Server, *[]string) {
	t.Helper()

	db, err := os.ReadFile(testDatabase)
	if err != nil {
		t.Fatal(err)
	}
	var archive bytes.Buffer
	gz := gzip.NewWriter(&archive)
	tw := tar.NewWriter(gz)
	_ = tw.WriteHeader(&tar.Header{Name: "GeoLite2-City_20260101/GeoLite2-City.mmdb", Mode: 0o644, Size: int64(len(db)), Typeflag: tar.TypeReg})
	_, _ = tw.Write(db)
	_ = tw.Close()
	_ = gz.Close()

	var seen []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, pass, _ := r.BasicAuth()
		seen = append(seen, r.URL.Path+"?"+r.URL.RawQuery+" "+user+":"+pass)
		if status != http.StatusOK {
			w.WriteHeader(status)

			return
		}
		_, _ = w.Write(archive.Bytes())
	}))
	t.Cleanup(srv.Close)

	return srv, &seen
}

func TestUpdateCommandDownloadsTheDatabase(t *testing.T) {
	srv, seen := downloadServer(t, 200)
	target := filepath.Join(t.TempDir(), "geo", "city.mmdb")
	client := app(t, map[string]string{
		"GEOIP_DATABASE_PATH": target, "MAXMIND_DOWNLOAD_URL": srv.URL + "/geoip/databases",
		"MAXMIND_ACCOUNT_ID": "42", "MAXMIND_LICENSE_KEY": "lic-secret",
	})

	res := client.Command("geoip:update")
	res.AssertSuccessful().AssertErrorOutputContains("Downloading GeoLite2-City").AssertErrorOutputContains("Database updated")
	res.AssertErrorOutputMissing("lic-secret")
	if len(*seen) != 1 || (*seen)[0] != "/geoip/databases/GeoLite2-City/download?suffix=tar.gz 42:lic-secret" {
		t.Fatalf("download requests = %v", *seen)
	}

	// The freshly downloaded database serves lookups right away.
	client.WithIP("2.125.160.216").Get("/locate").AssertOK().AssertJSONPath("city", "Boxford")
}

func TestUpdateCommandFlags(t *testing.T) {
	srv, seen := downloadServer(t, 200)
	dir := t.TempDir()
	custom := filepath.Join(dir, "country.mmdb")
	client := app(t, map[string]string{
		"GEOIP_DATABASE_PATH": filepath.Join(dir, "never.mmdb"), "MAXMIND_DOWNLOAD_URL": srv.URL,
		"MAXMIND_ACCOUNT_ID": "42", "MAXMIND_LICENSE_KEY": "lic",
	})

	client.Command("geoip:update --edition=GeoLite2-Country --path=" + custom).AssertSuccessful()
	if _, err := os.Stat(custom); err != nil {
		t.Errorf("--path ignored: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "never.mmdb")); err == nil {
		t.Error("the configured path must not be written when --path is given")
	}
	if len(*seen) != 1 || !strings.HasPrefix((*seen)[0], "/GeoLite2-Country/download") {
		t.Errorf("--edition ignored: %v", *seen)
	}
}

func TestUpdateCommandFailures(t *testing.T) {
	t.Run("missing credentials", func(t *testing.T) {
		res := app(t, map[string]string{}).Command("geoip:update")
		res.AssertFailed().AssertErrorOutputContains("MAXMIND_ACCOUNT_ID").AssertErrorOutputContains("MAXMIND_LICENSE_KEY")
	})
	t.Run("refused", func(t *testing.T) {
		srv, _ := downloadServer(t, 401)
		target := filepath.Join(t.TempDir(), "city.mmdb")
		res := app(t, map[string]string{
			"GEOIP_DATABASE_PATH": target, "MAXMIND_DOWNLOAD_URL": srv.URL, "MAXMIND_ACCOUNT_ID": "1", "MAXMIND_LICENSE_KEY": "lic-secret",
		}).Command("geoip:update")

		res.AssertFailed().AssertErrorOutputContains("401").AssertErrorOutputMissing("lic-secret")
		if !errors.Is(res.Err, geoip.ErrUpdate) || !errors.Is(res.Err, geoip.ErrAuth) {
			t.Errorf("err = %v, want ErrUpdate wrapping ErrAuth", res.Err)
		}
		if _, err := os.Stat(target); err == nil {
			t.Error("a refused download must not create the database")
		}
	})
	t.Run("bad edition", func(t *testing.T) {
		app(t, map[string]string{"MAXMIND_ACCOUNT_ID": "1", "MAXMIND_LICENSE_KEY": "k"}).Command("geoip:update --edition=../x").AssertFailed()
	})
}
