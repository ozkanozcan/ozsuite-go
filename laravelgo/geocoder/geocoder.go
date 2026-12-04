// Package geocoder geocodes and reverse geocodes in Laravel Go applications:
// an address, a place name or an IP address to coordinates, and coordinates
// to an address, through Google Maps, Nominatim (OpenStreetMap), Mapbox,
// OpenCage, HERE, Bing Maps and GeoPlugin, with a provider chain, caching in
// the application's cache, a result limit, locales and GeoJSON, WKT, WKB, GPX
// and KML dumpers. It is the Laravel Go counterpart of the PHP package
// toin0u/geocoder-laravel (GeocoderLaravel). It is a community package, not
// an official Laravel package.
//
// It is a thin adapter over the framework-independent core module
// github.com/ozkanozcan/ozsuite-go/geocoder: it reads the settings from the
// environment, builds the providers and the service, registers it, caches in
// the application's cache and adds the geocoder:geocode and geocoder:reverse
// commands.
//
// Install it in bootstrap/app.go:
//
//	Packages: []laravel.Package{geocoder.New()},
//
// then geocode from any context that carries the application (a request, a
// job or a command):
//
//	results, err := geocoder.Geocode(r, "1600 Amphitheatre Parkway, Mountain View, CA")
//	if best, ok := results.First(); ok {
//		fmt.Println(best.Coordinates.Latitude, best.Coordinates.Longitude)
//	}
package geocoder

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync/atomic"
	"time"

	core "github.com/ozkanozcan/ozsuite-go/geocoder"
	laravel "go.laravel.com"
	"go.laravel.com/config"
)

// Types of the core module, re-exported so applications import one package.
type (
	// Geocoder is the geocoding service: providers, a limit, a locale and a
	// cache. It is immutable; Using, WithLimit, WithLocale and WithoutCache
	// return configured copies.
	Geocoder = core.Geocoder
	// Address is one geocoding result.
	Address = core.Address
	// Results is the answer to a query.
	Results = core.Results
	// Provider is one geocoding backend. Implement it to add your own and
	// append it to Config.Providers.
	Provider = core.Provider
	// Cache stores finished queries. Set Config.Store to replace the
	// application cache.
	Cache = core.Cache
	// MemoryCache is an in-process Cache with a size limit.
	MemoryCache = core.MemoryCache
	// GeocodeQuery is a forward geocoding query.
	GeocodeQuery = core.GeocodeQuery
	// ReverseQuery is a reverse geocoding query.
	ReverseQuery = core.ReverseQuery
	// Coordinates is a WGS84 position.
	Coordinates = core.Coordinates
	// Bounds is a bounding box.
	Bounds = core.Bounds
	// Dumper turns an Address into GeoJSON, GPX, KML, WKB, WKT or your own format.
	Dumper = core.Dumper
	// APIError is a provider refusing a request.
	APIError = core.APIError
	// ChainError is a chain in which every provider failed.
	ChainError = core.ChainError
)

// NewMemoryCache returns an in-process cache holding at most maxEntries
// results (a default size when zero), for Config.Store.
func NewMemoryCache(maxEntries int) *MemoryCache { return core.NewMemoryCache(maxEntries) }

// Provider names, as used in GEOCODER_PROVIDERS.
const (
	// ProviderGoogleMaps is the Google Maps Geocoding API.
	ProviderGoogleMaps = core.ProviderGoogleMaps
	// ProviderNominatim is OpenStreetMap Nominatim.
	ProviderNominatim = core.ProviderNominatim
	// ProviderMapbox is the Mapbox Geocoding API.
	ProviderMapbox = core.ProviderMapbox
	// ProviderOpenCage is the OpenCage Geocoding API.
	ProviderOpenCage = core.ProviderOpenCage
	// ProviderHere is the HERE Geocoding and Search API.
	ProviderHere = core.ProviderHere
	// ProviderBingMaps is the Bing Maps Locations API.
	ProviderBingMaps = core.ProviderBingMaps
	// ProviderGeoPlugin is the GeoPlugin IP address service.
	ProviderGeoPlugin = core.ProviderGeoPlugin
)

// Errors of the core module, for errors.Is.
const (
	// ErrInvalidConfig wraps every configuration error.
	ErrInvalidConfig = core.ErrInvalidConfig
	// ErrInvalidArgument means a coordinate, query or argument is not valid.
	ErrInvalidArgument = core.ErrInvalidArgument
	// ErrUnsupported means the provider cannot answer this kind of query.
	ErrUnsupported = core.ErrUnsupported
	// ErrProviderNotFound means Using was given an unknown provider name.
	ErrProviderNotFound = core.ErrProviderNotFound
	// ErrInvalidDumper means the dumper name is not a supported format.
	ErrInvalidDumper = core.ErrInvalidDumper
)

// Category sentinels matching groups of provider errors.
var (
	// ErrAuth matches a provider refusing the key (HTTP 401 and 403).
	ErrAuth = core.ErrAuth
	// ErrRateLimited matches HTTP 402 and 429 and quota answers.
	ErrRateLimited = core.ErrRateLimited
)

// ErrNotRegistered means the package was not installed, or its Register
// failed.
var ErrNotRegistered = errors.New("geocoder: the package is not registered")

// DefaultProviders is the chain used when GEOCODER_PROVIDERS is not set,
// the same as the PHP package's default configuration.
var DefaultProviders = []string{core.ProviderGoogleMaps, core.ProviderGeoPlugin}

// Config is the package's settings, read from the environment by Register.
type Config struct {
	// Providers lists the providers in the order they are asked
	// (GEOCODER_PROVIDERS, comma separated): google_maps, nominatim, mapbox,
	// opencage, here, bing_maps, geo_plugin. With more than one, a chain is
	// the default provider and every provider stays selectable with Using.
	Providers []string
	// Cache turns on caching of results in the application cache
	// (GEOCODER_CACHE).
	Cache bool
	// CacheStore is the name of the cache store (GEOCODER_CACHE_STORE); empty
	// uses the default store.
	CacheStore string
	// CacheTTL is how long a result stays cached (GEOCODER_CACHE_DURATION,
	// seconds). Zero or less turns caching off.
	CacheTTL time.Duration
	// Limit is the default result limit (GEOCODER_LIMIT).
	Limit int
	// Locale is the default result language (GEOCODER_LOCALE), such as en or tr.
	Locale string
	// Timeout is the request timeout (GEOCODER_TIMEOUT, seconds).
	Timeout time.Duration
	// ConnectTimeout is the connection timeout (GEOCODER_CONNECT_TIMEOUT,
	// seconds).
	ConnectTimeout time.Duration

	// GoogleMapsAPIKey is the Google Maps key (GOOGLE_MAPS_API_KEY).
	GoogleMapsAPIKey string
	// GoogleMapsRegion is the default region bias, a ccTLD such as us
	// (GOOGLE_MAPS_LOCALE, the PHP package's variable name).
	GoogleMapsRegion string
	// GoogleMapsURL is the Google Maps host (GOOGLE_MAPS_URL).
	GoogleMapsURL string

	// NominatimURL is the Nominatim server (NOMINATIM_URL).
	NominatimURL string
	// NominatimUserAgent identifies your application (NOMINATIM_USER_AGENT).
	// Required by the public server.
	NominatimUserAgent string
	// NominatimReferer is an optional Referer (NOMINATIM_REFERER).
	NominatimReferer string
	// NominatimMinInterval spaces Nominatim requests
	// (NOMINATIM_MIN_INTERVAL_MS, milliseconds; the public server allows one
	// request per second). Zero means one second; use a negative value for no delay.
	NominatimMinInterval time.Duration

	// MapboxAccessToken is the Mapbox token (MAPBOX_ACCESS_TOKEN).
	MapboxAccessToken string
	// MapboxURL is the Mapbox host (MAPBOX_URL).
	MapboxURL string
	// OpenCageAPIKey is the OpenCage key (OPENCAGE_API_KEY).
	OpenCageAPIKey string
	// OpenCageURL is the OpenCage host (OPENCAGE_URL).
	OpenCageURL string
	// HereAPIKey is the HERE API key (HERE_API_KEY).
	HereAPIKey string
	// HereGeocodeURL is the HERE forward geocoding host (HERE_GEOCODE_URL).
	HereGeocodeURL string
	// HereReverseURL is the HERE reverse geocoding host (HERE_REVGEOCODE_URL).
	HereReverseURL string
	// BingMapsAPIKey is the Bing Maps key (BING_MAPS_API_KEY); Enterprise
	// accounts only, the service is retired for free accounts.
	BingMapsAPIKey string
	// BingMapsURL is the Bing Maps host (BING_MAPS_URL).
	BingMapsURL string
	// GeoPluginURL is the GeoPlugin endpoint (GEOPLUGIN_URL).
	GeoPluginURL string
	// GeoPluginAuthKey is the GeoPlugin key of a paid plan (GEOPLUGIN_AUTH_KEY).
	GeoPluginAuthKey string

	// ExtraProviders are providers of your own, registered after the
	// configured ones (not part of the chain). Not read from the environment.
	ExtraProviders []Provider
	// Store replaces the application cache when Cache is on. Not read from
	// the environment.
	Store Cache
	// HTTPClient replaces the HTTP client of the providers, for proxies and
	// tests. Not read from the environment.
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

	return fmt.Sprintf("geocoder.Config{Providers: %v, Cache: %t, CacheStore: %q, Limit: %d, Locale: %q, GoogleMapsAPIKey: %s, MapboxAccessToken: %s, OpenCageAPIKey: %s, HereAPIKey: %s, BingMapsAPIKey: %s, GeoPluginAuthKey: %s}",
		c.Providers, c.Cache, c.CacheStore, c.Limit, c.Locale, secret(c.GoogleMapsAPIKey), secret(c.MapboxAccessToken),
		secret(c.OpenCageAPIKey), secret(c.HereAPIKey), secret(c.BingMapsAPIKey), secret(c.GeoPluginAuthKey))
}

// GoString implements fmt.GoStringer with the same redaction as String.
func (c Config) GoString() string { return c.String() }

// Package installs the geocoder in a Laravel Go application. Create it with
// [New].
type Package struct {
	configure []func(*Config)
	state     atomic.Pointer[state]
}

type state struct {
	geocoder *core.Geocoder
	cfg      Config
}

// New returns the package. Each configure function changes the settings that
// Register read from the environment, before the service is built:
//
//	geocoder.New(func(c *geocoder.Config) { c.ExtraProviders = append(c.ExtraProviders, mine) })
func New(configure ...func(*Config)) *Package {
	return &Package{configure: configure}
}

// Register reads the GEOCODER_* settings, applies the configure functions,
// builds the providers and the service, and registers the package service and
// the geocoder:geocode and geocoder:reverse commands. It returns an error,
// which stops the application from starting, when a setting is invalid: an
// unknown provider or Nominatim without a user agent. A missing API key is
// reported when the provider is asked, so a chain can fall back. It is safe to
// call more than once.
func (p *Package) Register(app *laravel.Registrar) error {
	cfg := configFromEnv(app.Env())
	for _, change := range p.configure {
		if change != nil {
			change(&cfg)
		}
	}

	g, err := build(cfg)
	if err != nil {
		return err
	}
	p.state.Store(&state{geocoder: g, cfg: cfg})

	app.Services(p)
	app.Commands(&geocodeCommand{pkg: p}, &reverseCommand{pkg: p})

	return nil
}

// Geocoder returns the service built by Register, or nil before that.
func (p *Package) Geocoder() *Geocoder {
	if s := p.state.Load(); s != nil {
		return s.geocoder
	}

	return nil
}

// Config returns the settings Register ended up with, after the environment
// and the configure functions. It is the zero Config before Register.
func (p *Package) Config() Config {
	if s := p.state.Load(); s != nil {
		return s.cfg
	}

	return Config{}
}

// From returns the geocoder of the application that ctx carries (the
// Geocoder facade of the PHP package). Like laravel.ServicesOf it panics when
// the application did not install the package. Pass a context that carries
// the application (a request, a job or command context): the cache needs it.
//
//	results, err := geocoder.From(ctx).Using("nominatim").Geocode(ctx, "Ankara")
func From(ctx context.Context) *Geocoder {
	return laravel.ServicesOf[*Package](ctx).Geocoder()
}

// Geocode geocodes a text with the application's geocoder.
func Geocode(ctx context.Context, text string) (Results, error) {
	return From(ctx).Geocode(ctx, text)
}

// Reverse reverse geocodes a position with the application's geocoder.
func Reverse(ctx context.Context, latitude, longitude float64) (Results, error) {
	return From(ctx).Reverse(ctx, latitude, longitude)
}

func configFromEnv(env *config.Env) Config {
	seconds := func(name string, fallback int) time.Duration {
		return time.Duration(env.Int(name, fallback)) * time.Second
	}
	cfg := Config{
		Providers:  env.List("GEOCODER_PROVIDERS"),
		Cache:      env.Bool("GEOCODER_CACHE", true),
		CacheStore: env.String("GEOCODER_CACHE_STORE", ""),
		CacheTTL:   seconds("GEOCODER_CACHE_DURATION", 9999999),
		Limit:      env.Int("GEOCODER_LIMIT", core.DefaultLimit),
		Locale:     env.String("GEOCODER_LOCALE", ""),

		Timeout:        seconds("GEOCODER_TIMEOUT", 10),
		ConnectTimeout: seconds("GEOCODER_CONNECT_TIMEOUT", 5),

		GoogleMapsAPIKey: env.String("GOOGLE_MAPS_API_KEY", ""),
		GoogleMapsRegion: env.String("GOOGLE_MAPS_LOCALE", "us"),
		GoogleMapsURL:    env.String("GOOGLE_MAPS_URL", core.EndpointGoogleMaps),

		NominatimURL:         env.String("NOMINATIM_URL", core.EndpointNominatim),
		NominatimUserAgent:   env.String("NOMINATIM_USER_AGENT", ""),
		NominatimReferer:     env.String("NOMINATIM_REFERER", ""),
		NominatimMinInterval: time.Duration(env.Int("NOMINATIM_MIN_INTERVAL_MS", 1000)) * time.Millisecond,

		MapboxAccessToken: env.String("MAPBOX_ACCESS_TOKEN", ""),
		MapboxURL:         env.String("MAPBOX_URL", core.EndpointMapbox),
		OpenCageAPIKey:    env.String("OPENCAGE_API_KEY", ""),
		OpenCageURL:       env.String("OPENCAGE_URL", core.EndpointOpenCage),
		HereAPIKey:        env.String("HERE_API_KEY", ""),
		HereGeocodeURL:    env.String("HERE_GEOCODE_URL", core.EndpointHereGeocode),
		HereReverseURL:    env.String("HERE_REVGEOCODE_URL", core.EndpointHereReverse),
		BingMapsAPIKey:    env.String("BING_MAPS_API_KEY", ""),
		BingMapsURL:       env.String("BING_MAPS_URL", core.EndpointBingMaps),
		GeoPluginURL:      env.String("GEOPLUGIN_URL", core.EndpointGeoPlugin),
		GeoPluginAuthKey:  env.String("GEOPLUGIN_AUTH_KEY", ""),
	}
	if len(cfg.Providers) == 0 {
		cfg.Providers = append([]string(nil), DefaultProviders...)
	}

	return cfg
}

// chain returns the configured provider names, lowercased and without
// duplicates. google, osm, bing and geoplugin are accepted as aliases.
func (c Config) chain() []string {
	aliases := map[string]string{"google": core.ProviderGoogleMaps, "osm": core.ProviderNominatim, "bing": core.ProviderBingMaps, "geoplugin": core.ProviderGeoPlugin}

	var names []string
	seen := map[string]bool{}
	for _, name := range c.Providers {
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

func build(cfg Config) (*core.Geocoder, error) {
	httpOpts := []core.HTTPOption{core.WithTimeout(cfg.Timeout), core.WithConnectTimeout(cfg.ConnectTimeout)}
	if cfg.HTTPClient != nil {
		httpOpts = append(httpOpts, core.WithHTTPClient(cfg.HTTPClient))
	}

	var providers []core.Provider
	for _, name := range cfg.chain() {
		p, err := buildProvider(name, cfg, httpOpts)
		if err != nil {
			return nil, err
		}
		providers = append(providers, p)
	}
	if len(providers) == 0 && len(cfg.ExtraProviders) == 0 {
		return nil, fmt.Errorf("%w (set GEOCODER_PROVIDERS in your .env file)", core.ErrInvalidConfig)
	}

	logger := slog.Default()
	all := make([]core.Provider, 0, len(providers)+len(cfg.ExtraProviders)+1)
	if len(providers) > 1 {
		all = append(all, core.NewChain(logger, providers...))
	}
	all = append(all, providers...)
	for _, extra := range cfg.ExtraProviders {
		if extra != nil {
			all = append(all, extra)
		}
	}

	coreCfg := core.Config{Providers: all, Limit: max(cfg.Limit, 0), Locale: strings.TrimSpace(cfg.Locale), CacheTTL: cfg.CacheTTL, Logger: logger}
	switch {
	case cfg.Store != nil:
		coreCfg.Cache = cfg.Store
	case cfg.Cache && cfg.CacheTTL > 0:
		coreCfg.Cache = laravelCache{store: strings.TrimSpace(cfg.CacheStore), logger: logger}
	}

	return core.New(coreCfg)
}

func buildProvider(name string, cfg Config, httpOpts []core.HTTPOption) (core.Provider, error) {
	switch name {
	case core.ProviderGoogleMaps:
		return core.NewGoogleMaps(core.GoogleMapsConfig{APIKey: cfg.GoogleMapsAPIKey, Region: cfg.GoogleMapsRegion, URL: cfg.GoogleMapsURL}, httpOpts...)
	case core.ProviderNominatim:
		p, err := core.NewNominatim(core.NominatimConfig{URL: cfg.NominatimURL, UserAgent: cfg.NominatimUserAgent,
			Referer: cfg.NominatimReferer, MinInterval: cfg.NominatimMinInterval}, httpOpts...)

		return p, hint(err, "NOMINATIM_USER_AGENT")
	case core.ProviderMapbox:
		return core.NewMapbox(core.MapboxConfig{AccessToken: cfg.MapboxAccessToken, URL: cfg.MapboxURL}, httpOpts...)
	case core.ProviderOpenCage:
		return core.NewOpenCage(core.OpenCageConfig{APIKey: cfg.OpenCageAPIKey, URL: cfg.OpenCageURL}, httpOpts...)
	case core.ProviderHere:
		return core.NewHere(core.HereConfig{APIKey: cfg.HereAPIKey, GeocodeURL: cfg.HereGeocodeURL, ReverseURL: cfg.HereReverseURL}, httpOpts...)
	case core.ProviderBingMaps:
		return core.NewBingMaps(core.BingMapsConfig{APIKey: cfg.BingMapsAPIKey, URL: cfg.BingMapsURL}, httpOpts...)
	case core.ProviderGeoPlugin:
		return core.NewGeoPlugin(core.GeoPluginConfig{URL: cfg.GeoPluginURL, AuthKey: cfg.GeoPluginAuthKey}, httpOpts...)
	}

	return nil, fmt.Errorf("%w: unknown provider %q (use google_maps, nominatim, mapbox, opencage, here, bing_maps or geo_plugin)",
		core.ErrInvalidConfig, name)
}

// hint adds the environment variable to look at to a configuration error
// that does not name it already.
func hint(err error, vars string) error {
	if err == nil || strings.Contains(err.Error(), vars) {
		return err
	}

	return fmt.Errorf("%w (set %s in your .env file)", err, vars)
}
