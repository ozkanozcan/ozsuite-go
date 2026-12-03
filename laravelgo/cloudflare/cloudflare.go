// Package cloudflare adds Cloudflare's IP ranges and the real client IP to
// Laravel Go applications.
//
// It is a thin adapter over the framework-independent core module
// github.com/ozkanozcan/ozsuite-go/cloudflare: it reads the settings from the
// environment, loads Cloudflare's ranges into the application cache, adds the
// cloudflare:reload and cloudflare:view commands, an optional daily
// reload, a middleware that believes CF-Connecting-IP only behind Cloudflare,
// and the trusted proxies of the kernel. It is the counterpart of the PHP
// package monicahq/laravel-cloudflare and a community package, not an
// official Laravel package.
//
// Install it in bootstrap/app.go:
//
//	Packages: []laravel.Package{cloudflare.New()},
//
// Set LARAVEL_CLOUDFLARE_REPLACE_IP=true to install the middleware, then
// read the visitor with [IP].
package cloudflare

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	core "github.com/ozkanozcan/ozsuite-go/cloudflare"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/schedule"
	"go.laravel.com/web"
)

// Types and values of the core module, re-exported so applications import one package.
type (
	// Ranges is a set of IP networks.
	Ranges = core.Ranges
	// IPVersion selects which Cloudflare lists to load.
	IPVersion = core.IPVersion
	// Client downloads Cloudflare's lists.
	Client = core.Client
	// StatusError is Cloudflare answering with a non-2xx status.
	StatusError = core.StatusError
)

// IP versions, like the IP_VERSION_* constants of the PHP package.
const (
	// IPv4 loads only the IPv4 list.
	IPv4 = core.IPv4
	// IPv6 loads only the IPv6 list.
	IPv6 = core.IPv6
	// IPAny loads both lists.
	IPAny = core.IPAny
)

// ConnectingIPHeader is the header Cloudflare adds with the client's address.
const ConnectingIPHeader = core.ConnectingIPHeader

// Errors of the core module, for errors.Is.
var (
	// ErrInvalidRange means an entry is neither an IP address nor a CIDR range.
	ErrInvalidRange = core.ErrInvalidRange
	// ErrInvalidConfig wraps every configuration error.
	ErrInvalidConfig = core.ErrInvalidConfig
	// ErrLoad wraps every failure to load the lists from Cloudflare.
	ErrLoad = core.ErrLoad
)

// Functions of the core module.
var (
	// ParseRanges parses addresses and CIDR ranges.
	ParseRanges = core.ParseRanges
	// Bundled returns the Cloudflare ranges bundled with the core module.
	Bundled = core.Bundled
)

// localTTL is how long a parsed copy of the ranges is reused inside one
// process before the cache is read again.
const localTTL = time.Minute

// Config is the package's settings, read from the environment by Register.
type Config struct {
	core.Config

	// Enabled turns the middleware and the reload on (LARAVEL_CLOUDFLARE_ENABLED,
	// default true). When false, cloudflare:reload does nothing and the
	// middleware is not installed. Use it in tests.
	Enabled bool
	// ReplaceIP installs the global middleware, which makes the request's
	// RemoteAddr the CF-Connecting-IP value for requests from Cloudflare
	// (LARAVEL_CLOUDFLARE_REPLACE_IP, default false).
	ReplaceIP bool
	// TrustProxies adds the bundled Cloudflare ranges and Proxies to the
	// kernel's trusted proxies, so Request.IP follows X-Forwarded-For behind
	// Cloudflare (LARAVEL_CLOUDFLARE_TRUST_PROXIES, default false). The bundled
	// list is a snapshot of the core module.
	TrustProxies bool
	// Cache is the cache key of the ranges (LARAVEL_CLOUDFLARE_CACHE,
	// default "cloudflare.proxies").
	Cache string
	// CacheTTL is how long the cached ranges stay valid
	// (LARAVEL_CLOUDFLARE_CACHE_TTL in seconds, default 30 days). The PHP
	// package keeps them forever; cloudflare:reload renews the value.
	CacheTTL time.Duration
	// Proxies are extra trusted proxies, addresses or CIDR ranges, such as a
	// load balancer between Cloudflare and the application
	// (LARAVEL_CLOUDFLARE_PROXIES, comma separated). The counterpart of
	// TrustProxies::$alwaysTrustProxies.
	Proxies []string
	// Schedule registers cloudflare:reload daily in the scheduler
	// (LARAVEL_CLOUDFLARE_SCHEDULE, default false).
	Schedule bool
	// GetProxies replaces how the proxy list is loaded, like
	// LaravelCloudflare::getProxiesUsing(). It runs on cloudflare:reload and
	// on a cache miss. Nil loads Cloudflare's lists.
	GetProxies func(ctx context.Context) ([]string, error)
}

// Package installs Cloudflare support in a Laravel Go application. Create it with [New].
type Package struct {
	configure []func(*Config)
	service   atomic.Pointer[Service]
}

// New returns the package. Each configure function changes the settings that
// Register read from the environment, before the service is built.
func New(configure ...func(*Config)) *Package {
	return &Package{configure: configure}
}

// Register reads the LARAVEL_CLOUDFLARE_* settings, applies the configure
// functions, builds the [Service], registers the cloudflare:reload and
// cloudflare:view commands and, depending on the settings, the middleware, the
// trusted proxies and the daily reload. It returns an error, which stops the
// application from starting, when a setting is invalid. It is safe to call
// more than once.
func (p *Package) Register(app *laravel.Registrar) error {
	cfg := configFromEnv(app.Env())
	for _, change := range p.configure {
		change(&cfg)
	}

	service, err := newService(cfg)
	if err != nil {
		return err
	}
	p.service.Store(service)

	app.Services(p)
	app.Commands(&reloadCommand{service: service}, &viewCommand{service: service})

	if cfg.Enabled && cfg.ReplaceIP {
		middleware := Middleware{Service: service, ReplaceRemoteAddr: true}
		app.Middleware(func(m *laravel.Middleware) {
			m.Global.Remove(middleware)
			m.Global.Append(middleware)
		})
	}
	if cfg.Enabled && cfg.TrustProxies {
		trusted := core.Bundled().Merge(service.extra).Strings()
		app.Middleware(func(m *laravel.Middleware) {
			for _, proxy := range m.Proxies {
				if proxy == "*" {
					return
				}
			}
			m.Proxies = append(m.Proxies, trusted...)
		})
	}
	if cfg.Enabled && cfg.Schedule {
		app.Schedule(func(_ context.Context, s *schedule.Schedule) {
			s.Command("cloudflare:reload").Daily()
		})
	}

	return nil
}

// Service returns the Service built by Register, or nil before that.
func (p *Package) Service() *Service { return p.service.Load() }

// From returns the Service of the application that ctx carries. Like
// laravel.ServicesOf it panics when the application did not install the package.
func From(ctx context.Context) *Service {
	return laravel.ServicesOf[*Package](ctx).Service()
}

func configFromEnv(env *config.Env) Config {
	return Config{
		Config: core.Config{
			URL:      env.String("LARAVEL_CLOUDFLARE_URL", core.DefaultURL),
			IPv4Path: env.String("LARAVEL_CLOUDFLARE_IPV4_PATH", "ips-v4"),
			IPv6Path: env.String("LARAVEL_CLOUDFLARE_IPV6_PATH", "ips-v6"),
			Timeout:  time.Duration(env.Int("LARAVEL_CLOUDFLARE_TIMEOUT", 10)) * time.Second,
		},
		Enabled:      env.Bool("LARAVEL_CLOUDFLARE_ENABLED", true),
		ReplaceIP:    env.Bool("LARAVEL_CLOUDFLARE_REPLACE_IP", false),
		TrustProxies: env.Bool("LARAVEL_CLOUDFLARE_TRUST_PROXIES", false),
		Cache:        env.String("LARAVEL_CLOUDFLARE_CACHE", "cloudflare.proxies"),
		CacheTTL:     time.Duration(env.Int("LARAVEL_CLOUDFLARE_CACHE_TTL", 2_592_000)) * time.Second,
		Proxies:      env.List("LARAVEL_CLOUDFLARE_PROXIES"),
		Schedule:     env.Bool("LARAVEL_CLOUDFLARE_SCHEDULE", false),
	}
}

// Middleware is the global middleware that applies the Cloudflare rules. The
// package installs it when LARAVEL_CLOUDFLARE_REPLACE_IP is on; an application
// may also add it itself with m.Global.Append(cloudflare.Middleware{Service: s})
// to read [IP] without replacing RemoteAddr.
//
//   - A request whose TCP peer is in Cloudflare's ranges (from the cache,
//     loaded and cached on a miss) or in LARAVEL_CLOUDFLARE_PROXIES, and that
//     carries a valid CF-Connecting-IP, gets that address in its context,
//     readable with [IP]. When ReplaceRemoteAddr is true (the package sets it
//     from LARAVEL_CLOUDFLARE_REPLACE_IP) it also becomes the request's
//     RemoteAddr, like the PHP replace_ip option.
//   - From any other peer the CF-Connecting-IP header is removed, so a visitor
//     cannot forge it.
//
// Request.IP is computed by the kernel before middleware run and cannot be
// changed by one. To make Request.IP the visitor, trust Cloudflare in the
// kernel with LARAVEL_CLOUDFLARE_TRUST_PROXIES=true: it then follows
// X-Forwarded-For. Without a Service the middleware does nothing.
type Middleware struct {
	// Service supplies the ranges and the enabled switch.
	Service *Service
	// ReplaceRemoteAddr also replaces http.Request.RemoteAddr.
	ReplaceRemoteAddr bool
}

// Handle implements web.Middleware.
func (m Middleware) Handle(r *web.Request, next web.Next) *web.Response {
	if m.Service == nil || !m.Service.Enabled() {
		return next(r)
	}

	return next(r.WithHTTP(core.Apply(r.Request, m.Service.Ranges(r.Context()), m.ReplaceRemoteAddr)))
}

// IP returns the real client address of a request: the one Cloudflare reported
// in CF-Connecting-IP when the [Middleware] found one, otherwise the kernel's
// Request.IP.
func IP(r *web.Request) string {
	if address, ok := core.FromContext(r.Context()); ok {
		return address.String()
	}

	return r.IP()
}

// BehindCloudflare reports whether the request came through Cloudflare: the
// connection was from a trusted range and carried a valid CF-Connecting-IP.
func BehindCloudflare(r *web.Request) bool {
	_, ok := core.FromContext(r.Context())

	return ok
}

// RealIP is the net/http form of [IP], for standard handlers.
func RealIP(r *http.Request) string { return core.RealIP(r) }

// Service loads, caches and serves Cloudflare's proxies: the Go form of
// LaravelCloudflare::getProxies() plus the cache handling of the commands and
// the middleware. Get it with [From].
type Service struct {
	cfg    Config
	client *core.Client
	extra  core.Ranges

	mu     sync.Mutex
	local  core.Ranges
	loaded time.Time
}

func newService(cfg Config) (*Service, error) {
	if cfg.Cache == "" {
		return nil, fmt.Errorf("%w: the cache key must not be empty", core.ErrInvalidConfig)
	}
	if cfg.CacheTTL <= 0 {
		return nil, fmt.Errorf("%w: LARAVEL_CLOUDFLARE_CACHE_TTL must be positive", core.ErrInvalidConfig)
	}

	client, err := core.New(cfg.Config)
	if err != nil {
		return nil, err
	}
	extra, err := core.ParseRanges(cfg.Proxies...)
	if err != nil {
		return nil, fmt.Errorf("%w: LARAVEL_CLOUDFLARE_PROXIES: %w", core.ErrInvalidConfig, err)
	}

	return &Service{cfg: cfg, client: client, extra: extra}, nil
}

// Enabled reports whether the package is enabled (LARAVEL_CLOUDFLARE_ENABLED).
func (s *Service) Enabled() bool { return s.cfg.Enabled }

// CacheKey returns the cache key the proxies are stored under.
func (s *Service) CacheKey() string { return s.cfg.Cache }

// Client returns the core client that downloads the lists.
func (s *Service) Client() *Client { return s.client }

// GetProxies gets the proxy addresses from Cloudflare, or from Config.GetProxies
// when one is set (LaravelCloudflare::getProxies()). Nothing is cached.
func (s *Service) GetProxies(ctx context.Context) ([]string, error) {
	if s.cfg.GetProxies != nil {
		return s.cfg.GetProxies(ctx)
	}

	return s.client.Load(ctx, core.IPAny)
}

// Reload loads the proxies and stores them in the application cache, as
// cloudflare:reload does. A list that does not parse is refused, so it can
// never break every request.
func (s *Service) Reload(ctx context.Context) ([]string, error) {
	proxies, err := s.GetProxies(ctx)
	if err != nil {
		return nil, err
	}
	if _, err := core.ParseRanges(proxies...); err != nil {
		return nil, err
	}
	if err := cachePut(ctx, s.cfg.Cache, proxies, s.cfg.CacheTTL); err != nil {
		return nil, err
	}

	s.mu.Lock()
	s.loaded = time.Time{}
	s.mu.Unlock()

	return proxies, nil
}

// Cached returns the proxies stored in the cache, and false when there are none
// (cloudflare:view).
func (s *Service) Cached(ctx context.Context) ([]string, bool, error) {
	return cacheGet(ctx, s.cfg.Cache)
}

// Ranges returns the ranges the middleware trusts: Cloudflare's proxies from
// the cache (loaded and cached on a miss, like Cache::rememberForever in the
// PHP middleware) merged with LARAVEL_CLOUDFLARE_PROXIES. A parsed copy is
// reused for a minute inside the process.
//
// When Cloudflare cannot be reached and nothing is cached, the ranges bundled
// with the core module are used, so a network failure never turns every
// request into an error. That fallback is not cached.
func (s *Service) Ranges(ctx context.Context) core.Ranges {
	s.mu.Lock()
	if !s.loaded.IsZero() && time.Since(s.loaded) < localTTL {
		ranges := s.local
		s.mu.Unlock()

		return ranges
	}
	s.mu.Unlock()

	cloudflare, err := s.cloudflareRanges(ctx)
	if err != nil {
		cloudflare = core.Bundled()
	}
	ranges := cloudflare.Merge(s.extra)

	s.mu.Lock()
	s.local, s.loaded = ranges, time.Now()
	s.mu.Unlock()

	return ranges
}

func (s *Service) cloudflareRanges(ctx context.Context) (core.Ranges, error) {
	cached, ok, err := s.Cached(ctx)
	if err != nil {
		return core.Ranges{}, err
	}
	if ok {
		if ranges, err := core.ParseRanges(cached...); err == nil && !ranges.Empty() {
			return ranges, nil
		}
	}

	proxies, err := s.Reload(ctx)
	if err != nil {
		return core.Ranges{}, err
	}

	return core.ParseRanges(proxies...)
}

var errNotRegistered = errors.New("cloudflare: the package is not registered")
