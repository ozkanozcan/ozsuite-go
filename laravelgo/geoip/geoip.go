// Package geoip locates IP addresses in Laravel Go applications: country,
// city, coordinates, time zone and currency, from a local MaxMind GeoLite2
// database or from ipinfo.io, ip-api.com, ipdata.co, ipgeolocation.io and the
// MaxMind web service, with a fallback chain, caching and a default location
// for local addresses. It is the Laravel Go counterpart of the PHP packages
// torann/geoip and stevebauman/location. It is a community package, not an
// official Laravel package.
//
// It is a thin adapter over the framework-independent core module
// github.com/ozkanozcan/ozsuite-go/geoip: it reads the settings from the
// environment, builds the lookup client, registers it as a service, caches in
// the application's cache and adds the geoip:update command. The local database
// is read by github.com/oschwald/geoip2-golang/v2 from MaxMind.
//
// Install it in bootstrap/app.go:
//
//	Packages: []laravel.Package{geoip.New()},
//
// then locate the visitor of a request with [Locate], or any address with
// [From]:
//
//	func welcome(r *web.Request) *web.Response {
//		loc := geoip.Locate(r)
//		return web.Text("Hello from " + loc.Country)
//	}
package geoip

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	core "github.com/ozkanozcan/ozsuite-go/geoip"
	laravel "go.laravel.com"
	"go.laravel.com/config"
)

// Types of the core module, re-exported so applications import one package.
type (
	// Client is the lookup service: a driver chain, a cache and a default
	// location.
	Client = core.Client
	// Location is where an IP address is: country, city, coordinates, time
	// zone, currency.
	Location = core.Location
	// Driver is one source of locations. Implement it to add your own and
	// append it to Config.Drivers.
	Driver = core.Driver
	// Cache stores finished lookups. Set Config.Store to replace the
	// application cache.
	Cache = core.Cache
	// MemoryCache is an in-process Cache with a size limit.
	MemoryCache = core.MemoryCache
	// APIError is a web service refusing a lookup.
	APIError = core.APIError
	// DriverError names the driver that failed in a lookup chain.
	DriverError = core.DriverError
	// UpdateReport describes what a database update produced.
	UpdateReport = core.UpdateReport
)

// Driver names, as used in GEOIP_DRIVER and GEOIP_FALLBACK.
const (
	// DriverMaxMindDatabase reads a local MaxMind GeoLite2 / GeoIP2 database.
	DriverMaxMindDatabase = core.DriverMaxMindDatabase
	// DriverMaxMindAPI asks the MaxMind GeoIP web service.
	DriverMaxMindAPI = core.DriverMaxMindAPI
	// DriverIPInfo asks ipinfo.io.
	DriverIPInfo = core.DriverIPInfo
	// DriverIPAPI asks ip-api.com.
	DriverIPAPI = core.DriverIPAPI
	// DriverIPData asks ipdata.co.
	DriverIPData = core.DriverIPData
	// DriverIPGeolocation asks ipgeolocation.io.
	DriverIPGeolocation = core.DriverIPGeolocation
)

// Errors of the core module, for errors.Is.
const (
	// ErrInvalidConfig wraps every configuration error.
	ErrInvalidConfig = core.ErrInvalidConfig
	// ErrInvalidIP means a string or the request's client address is not an IP
	// address.
	ErrInvalidIP = core.ErrInvalidIP
	// ErrNotFound means no driver knows the address.
	ErrNotFound = core.ErrNotFound
	// ErrDatabase means the local MaxMind database is missing or unusable.
	ErrDatabase = core.ErrDatabase
	// ErrUpdate wraps every failure of geoip:update.
	ErrUpdate = core.ErrUpdate
)

// Category sentinels matching groups of web service errors.
var (
	// ErrAuth matches HTTP 401 and 403 from a web service.
	ErrAuth = core.ErrAuth
	// ErrRateLimited matches HTTP 429 and quota errors from a web service.
	ErrRateLimited = core.ErrRateLimited
)

// ErrNotRegistered means the package was not installed, or its Register
// failed.
var ErrNotRegistered = errors.New("geoip: the package is not registered")

// Config is the package's settings, read from the environment by Register.
type Config struct {
	// Driver is the primary driver (GEOIP_DRIVER): maxmind_database,
	// maxmind_api, ipinfo, ip_api, ipdata or ipgeolocation.
	Driver string
	// Fallback lists the drivers tried when the primary one fails or does not
	// know the address (GEOIP_FALLBACK, comma separated).
	Fallback []string

	// DatabasePath is the .mmdb file (GEOIP_DATABASE_PATH).
	DatabasePath string
	// DatabaseEdition is the edition geoip:update downloads
	// (GEOIP_DATABASE_EDITION).
	DatabaseEdition string
	// DownloadURL is the database download base URL (MAXMIND_DOWNLOAD_URL).
	DownloadURL string

	// MaxMindAccountID is the MaxMind account ID (MAXMIND_ACCOUNT_ID), for the
	// web service and the database download.
	MaxMindAccountID string
	// MaxMindLicenseKey is the MaxMind license key (MAXMIND_LICENSE_KEY).
	MaxMindLicenseKey string
	// MaxMindAPIURL is the MaxMind web service endpoint (MAXMIND_API_URL).
	MaxMindAPIURL string

	// IPInfoToken is the ipinfo.io token (IPINFO_TOKEN).
	IPInfoToken string
	// IPInfoURL is the ipinfo.io base URL (IPINFO_URL).
	IPInfoURL string
	// IPAPIKey is the ip-api.com key of a paid plan (IPAPI_KEY).
	IPAPIKey string
	// IPAPIURL is the ip-api.com endpoint (IPAPI_URL).
	IPAPIURL string
	// IPDataKey is the ipdata.co key (IPDATA_KEY).
	IPDataKey string
	// IPDataURL is the ipdata.co base URL (IPDATA_URL).
	IPDataURL string
	// IPGeolocationKey is the ipgeolocation.io key (IPGEOLOCATION_KEY).
	IPGeolocationKey string
	// IPGeolocationURL is the ipgeolocation.io endpoint (IPGEOLOCATION_URL).
	IPGeolocationURL string

	// Locale is the language of place names (GEOIP_LOCALE): en, de, es, fr,
	// ja, pt-BR, ru or zh-CN.
	Locale string
	// Cache turns on caching of lookups in the application cache (GEOIP_CACHE).
	Cache bool
	// CacheTTL is how long a lookup stays cached (GEOIP_CACHE_TTL, seconds).
	CacheTTL time.Duration
	// Timeout is the request timeout of the web service drivers
	// (GEOIP_TIMEOUT, seconds).
	Timeout time.Duration
	// ConnectTimeout is their connection timeout (GEOIP_CONNECT_TIMEOUT,
	// seconds).
	ConnectTimeout time.Duration

	// Default is the location of private and local addresses and of failed
	// lookups (GEOIP_DEFAULT_*). New Haven, Connecticut, by default.
	Default Location
	// TrustCloudflare answers from the Cloudflare visitor location headers
	// when a request carries them (GEOIP_TRUST_CLOUDFLARE). Only turn it on
	// when every request really comes through Cloudflare: clients can send
	// those headers themselves.
	TrustCloudflare bool

	// Drivers are extra drivers of your own, tried after the configured ones.
	// Not read from the environment.
	Drivers []Driver
	// Store replaces the application cache when Cache is on. Not read from
	// the environment.
	Store Cache
	// HTTPClient replaces the HTTP client of the web service drivers and the
	// updater, for proxies and tests. Not read from the environment.
	HTTPClient *http.Client
}

// String returns the settings without any secrets, so logging a Config is
// safe.
func (c Config) String() string {
	secret := func(v string) string {
		if v == "" {
			return "<unset>"
		}

		return "<redacted>"
	}

	return fmt.Sprintf("geoip.Config{Driver: %q, Fallback: %v, DatabasePath: %q, MaxMindAccountID: %q, MaxMindLicenseKey: %s, IPInfoToken: %s, IPAPIKey: %s, IPDataKey: %s, IPGeolocationKey: %s, Cache: %t}",
		c.Driver, c.Fallback, c.DatabasePath, c.MaxMindAccountID, secret(c.MaxMindLicenseKey), secret(c.IPInfoToken),
		secret(c.IPAPIKey), secret(c.IPDataKey), secret(c.IPGeolocationKey), c.Cache)
}

// GoString implements fmt.GoStringer with the same redaction as String.
func (c Config) GoString() string { return c.String() }

// Package installs GeoIP in a Laravel Go application. Create it with [New].
type Package struct {
	configure []func(*Config)
	state     atomic.Pointer[state]
}

// state is what Register built.
type state struct {
	client *core.Client
	cfg    Config
}

// New returns the package. Each configure function changes the settings that
// Register read from the environment, before the client is built:
//
//	geoip.New(func(c *geoip.Config) { c.Drivers = append(c.Drivers, myDriver) })
func New(configure ...func(*Config)) *Package {
	return &Package{configure: configure}
}

// Register reads the GEOIP_* settings, applies the configure functions, builds
// the lookup client and registers the package service and the geoip:update
// command. It returns an error, which stops the application from starting,
// when a setting is invalid: an unknown driver, a missing key or an unsupported
// locale. A missing database file is not an error, so the application can start
// before the first download. It is safe to call more than once.
func (p *Package) Register(app *laravel.Registrar) error {
	cfg := configFromEnv(app.Env())
	for _, change := range p.configure {
		if change != nil {
			change(&cfg)
		}
	}

	client, err := buildClient(cfg)
	if err != nil {
		return err
	}
	p.state.Store(&state{client: client, cfg: cfg})

	app.Services(p)
	app.Commands(&updateCommand{pkg: p})

	return nil
}

// Client returns the lookup client built by Register, or nil before that.
func (p *Package) Client() *Client {
	if s := p.state.Load(); s != nil {
		return s.client
	}

	return nil
}

// Config returns the settings Register ended up with, after the environment and
// the configure functions. It is the zero Config before Register.
func (p *Package) Config() Config {
	if s := p.state.Load(); s != nil {
		return s.cfg
	}

	return Config{}
}

// From returns the lookup client of the application that ctx carries. Like
// laravel.ServicesOf it panics when the application did not install the
// package. Pass a context that carries the application (a request, a job or
// command context): the cache needs it.
//
//	loc, err := geoip.From(ctx).Locate(ctx, "81.2.69.142")
func From(ctx context.Context) *Client {
	return laravel.ServicesOf[*Package](ctx).Client()
}

func configFromEnv(env *config.Env) Config {
	seconds := func(name string, fallback int) time.Duration {
		return time.Duration(env.Int(name, fallback)) * time.Second
	}
	float := func(name string, fallback float64) float64 {
		return env.Value(name, fallback, func(s string) (float64, error) { return strconv.ParseFloat(strings.TrimSpace(s), 64) })
	}

	def := core.DefaultLocation()

	return Config{
		Driver:          env.String("GEOIP_DRIVER", core.DriverMaxMindDatabase),
		Fallback:        env.List("GEOIP_FALLBACK"),
		DatabasePath:    env.String("GEOIP_DATABASE_PATH", "storage/app/geoip/GeoLite2-City.mmdb"),
		DatabaseEdition: env.String("GEOIP_DATABASE_EDITION", core.DefaultEdition),
		DownloadURL:     env.String("MAXMIND_DOWNLOAD_URL", core.EndpointMaxMindDownload),

		MaxMindAccountID:  env.String("MAXMIND_ACCOUNT_ID", ""),
		MaxMindLicenseKey: env.String("MAXMIND_LICENSE_KEY", ""),
		MaxMindAPIURL:     env.String("MAXMIND_API_URL", core.EndpointMaxMindGeoLite),

		IPInfoToken:      env.String("IPINFO_TOKEN", ""),
		IPInfoURL:        env.String("IPINFO_URL", core.EndpointIPInfo),
		IPAPIKey:         env.String("IPAPI_KEY", ""),
		IPAPIURL:         env.String("IPAPI_URL", core.EndpointIPAPI),
		IPDataKey:        env.String("IPDATA_KEY", ""),
		IPDataURL:        env.String("IPDATA_URL", core.EndpointIPData),
		IPGeolocationKey: env.String("IPGEOLOCATION_KEY", ""),
		IPGeolocationURL: env.String("IPGEOLOCATION_URL", core.EndpointIPGeolocation),

		Locale:         env.String("GEOIP_LOCALE", core.LocaleEnglish),
		Cache:          env.Bool("GEOIP_CACHE", true),
		CacheTTL:       seconds("GEOIP_CACHE_TTL", 86400),
		Timeout:        seconds("GEOIP_TIMEOUT", 5),
		ConnectTimeout: seconds("GEOIP_CONNECT_TIMEOUT", 3),

		Default: Location{
			ISOCode:    env.String("GEOIP_DEFAULT_ISO_CODE", def.ISOCode),
			Country:    env.String("GEOIP_DEFAULT_COUNTRY", def.Country),
			City:       env.String("GEOIP_DEFAULT_CITY", def.City),
			State:      env.String("GEOIP_DEFAULT_STATE", def.State),
			StateName:  env.String("GEOIP_DEFAULT_STATE_NAME", def.StateName),
			PostalCode: env.String("GEOIP_DEFAULT_POSTAL_CODE", def.PostalCode),
			Lat:        float("GEOIP_DEFAULT_LAT", def.Lat),
			Lon:        float("GEOIP_DEFAULT_LON", def.Lon),
			Timezone:   env.String("GEOIP_DEFAULT_TIMEZONE", def.Timezone),
			Continent:  env.String("GEOIP_DEFAULT_CONTINENT", def.Continent),
			Currency:   env.String("GEOIP_DEFAULT_CURRENCY", def.Currency),
			Default:    true,
		},
		TrustCloudflare: env.Bool("GEOIP_TRUST_CLOUDFLARE", false),
	}
}

// chain returns the configured driver names in order, lowercased and without
// duplicates. "maxmind" and "ipapi" are accepted as aliases.
func (c Config) chain() []string {
	aliases := map[string]string{"maxmind": core.DriverMaxMindDatabase, "ipapi": core.DriverIPAPI, "ip-api": core.DriverIPAPI}

	var names []string
	seen := map[string]bool{}
	for _, name := range append([]string{c.Driver}, c.Fallback...) {
		name = strings.ToLower(strings.TrimSpace(name))
		if alias, ok := aliases[name]; ok {
			name = alias
		}
		if name != "" && !seen[name] {
			seen[name] = true
			names = append(names, name)
		}
	}

	return names
}

func buildClient(cfg Config) (*core.Client, error) {
	httpOpts := []core.HTTPOption{core.WithTimeout(cfg.Timeout), core.WithConnectTimeout(cfg.ConnectTimeout)}
	if cfg.HTTPClient != nil {
		httpOpts = append(httpOpts, core.WithHTTPClient(cfg.HTTPClient))
	}

	var drivers []core.Driver
	for _, name := range cfg.chain() {
		driver, err := buildDriver(name, cfg, httpOpts)
		if err != nil {
			return nil, err
		}
		drivers = append(drivers, driver)
	}
	for _, extra := range cfg.Drivers {
		if extra != nil {
			drivers = append(drivers, extra)
		}
	}
	if len(drivers) == 0 {
		return nil, fmt.Errorf("%w (set GEOIP_DRIVER in your .env file)", core.ErrInvalidConfig)
	}

	logger := slog.Default()
	coreCfg := core.Config{Drivers: drivers, Default: cfg.Default, CacheTTL: cfg.CacheTTL}
	switch {
	case cfg.Store != nil:
		coreCfg.Cache = cfg.Store
	case cfg.Cache:
		coreCfg.Cache = laravelCache{logger: logger}
	}

	return core.New(coreCfg, core.WithLogger(logger))
}

func buildDriver(name string, cfg Config, httpOpts []core.HTTPOption) (core.Driver, error) {
	switch name {
	case core.DriverMaxMindDatabase:
		return core.NewMaxMindDatabase(core.MaxMindDatabaseConfig{Path: cfg.DatabasePath, Locale: cfg.Locale})
	case core.DriverMaxMindAPI:
		d, err := core.NewMaxMindAPI(core.MaxMindAPIConfig{AccountID: cfg.MaxMindAccountID, LicenseKey: cfg.MaxMindLicenseKey,
			Locale: cfg.Locale, URL: cfg.MaxMindAPIURL}, httpOpts...)

		return d, hint(err, "MAXMIND_ACCOUNT_ID and MAXMIND_LICENSE_KEY")
	case core.DriverIPInfo:
		return core.NewIPInfo(core.IPInfoConfig{Token: cfg.IPInfoToken, URL: cfg.IPInfoURL}, httpOpts...)
	case core.DriverIPAPI:
		return core.NewIPAPI(core.IPAPIConfig{Key: cfg.IPAPIKey, URL: cfg.IPAPIURL}, httpOpts...)
	case core.DriverIPData:
		d, err := core.NewIPData(core.IPDataConfig{Key: cfg.IPDataKey, URL: cfg.IPDataURL}, httpOpts...)

		return d, hint(err, "IPDATA_KEY")
	case core.DriverIPGeolocation:
		d, err := core.NewIPGeolocation(core.IPGeolocationConfig{Key: cfg.IPGeolocationKey, URL: cfg.IPGeolocationURL}, httpOpts...)

		return d, hint(err, "IPGEOLOCATION_KEY")
	}

	return nil, fmt.Errorf("%w: unknown driver %q (use maxmind_database, maxmind_api, ipinfo, ip_api, ipdata or ipgeolocation)",
		core.ErrInvalidConfig, name)
}

// hint adds the environment variable to look at to a configuration error.
func hint(err error, vars string) error {
	if err == nil {
		return nil
	}

	return fmt.Errorf("%w (set %s in your .env file)", err, vars)
}
