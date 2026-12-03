// Package disposableemail is the Laravel Go adapter of the disposableemail core
// module (github.com/ozkanozcan/ozsuite-go/disposableemail): a disposable email
// domain list kept in storage and cache, an Indisposable validation rule, the
// disposable:update command and a scheduler hook. It is the Go counterpart of
// the PHP package propaganistas/laravel-disposable-email and a community
// package, not an official Laravel package.
//
// Install it in bootstrap/app.go:
//
//	Packages: []laravel.Package{disposableemail.New()},
//
// then validate with the rule:
//
//	rule.Field(&f.Email, rule.Required, rule.Email, disposableemail.Indisposable{})
//
// or ask the checker directly with [From]. The bundled list is used until
// disposable:update stores a fresher one. Set DISPOSABLE_EMAIL_UPDATE_SCHEDULE
// (for example "daily") to refresh it from the scheduler.
package disposableemail

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	core "github.com/ozkanozcan/ozsuite-go/disposableemail"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/schedule"
)

// Types and values of the core module, re-exported so applications import one
// package.
type (
	// Checker decides whether an email address is disposable.
	Checker = core.Checker
	// Fetcher downloads one source and returns its domains.
	Fetcher = core.Fetcher
	// FetcherFunc adapts a function to Fetcher.
	FetcherFunc = core.FetcherFunc
	// HTTPFetcher fetches a JSON array of domains over http(s).
	HTTPFetcher = core.HTTPFetcher
	// MXResolver returns the mail exchanger hosts of a domain.
	MXResolver = core.MXResolver
)

// DefaultSource is the public list the package fetches by default.
const DefaultSource = core.DefaultSource

// Errors of the core module, for errors.Is.
var (
	// ErrInvalidSource means a source did not return a non-empty JSON array of domains.
	ErrInvalidSource = core.ErrInvalidSource
	// ErrNoSources means DISPOSABLE_EMAIL_SOURCES is empty.
	ErrNoSources = core.ErrNoSources
	// ErrEmptyList means a list without domains was refused.
	ErrEmptyList = core.ErrEmptyList
	// ErrNotRegistered means the package is not installed in the application.
	ErrNotRegistered = errors.New("disposableemail: the package is not registered")
)

// Config is the package's settings, read from the environment by Register.
type Config struct {
	// Sources are the URLs returning JSON arrays of domains, merged by
	// disposable:update (DISPOSABLE_EMAIL_SOURCES, comma separated). Default:
	// the public disposable/disposable-email-domains list.
	Sources []string
	// Storage is the writable file holding the updated list
	// (DISPOSABLE_EMAIL_STORAGE). The bundled list is used while it does not
	// exist. Default: storage/framework/disposable_domains.json.
	Storage string
	// Whitelist holds exact domains to allow (DISPOSABLE_EMAIL_WHITELIST).
	Whitelist []string
	// Blacklist holds extra domains to reject (DISPOSABLE_EMAIL_BLACKLIST).
	Blacklist []string
	// IncludeSubdomains also rejects subdomains of listed domains
	// (DISPOSABLE_EMAIL_INCLUDE_SUBDOMAINS, default false).
	IncludeSubdomains bool
	// CacheEnabled shares the list through the application cache so every
	// process sees an update (DISPOSABLE_EMAIL_CACHE, default true).
	CacheEnabled bool
	// CacheStore names the cache store, "default" for the application's
	// default (DISPOSABLE_EMAIL_CACHE_STORE).
	CacheStore string
	// CacheKey is the cache key (DISPOSABLE_EMAIL_CACHE_KEY, default
	// "disposable_email:domains").
	CacheKey string
	// CacheTTL is how long the cached list lives
	// (DISPOSABLE_EMAIL_CACHE_TTL, seconds, default 86400). It is refreshed
	// from storage when it expires.
	CacheTTL time.Duration
	// RefreshInterval is how often a running process looks for a list updated
	// by another process, such as the disposable:update command
	// (DISPOSABLE_EMAIL_REFRESH, seconds, default 300).
	RefreshInterval time.Duration
	// UpdateSchedule schedules disposable:update with the application
	// scheduler (DISPOSABLE_EMAIL_UPDATE_SCHEDULE): "hourly", "daily",
	// "weekly", "monthly" or a cron expression. Empty means not scheduled.
	UpdateSchedule string
	// Timeout is the HTTP timeout of one source fetch
	// (DISPOSABLE_EMAIL_TIMEOUT, seconds, default 30).
	Timeout time.Duration

	// Fetcher replaces the HTTP fetcher, for example to go through a proxy.
	// Not read from the environment.
	Fetcher Fetcher
	// HTTPClient replaces the client of the default fetcher. Not read from the
	// environment.
	HTTPClient *http.Client
	// MXResolver replaces the DNS lookup of MX inspection. Not read from the
	// environment.
	MXResolver MXResolver
}

// snapshot is one loaded list.
type snapshot struct {
	checker *core.Checker
	version string
	checked time.Time
}

// Package installs the disposable email checker in a Laravel Go application.
// Create it with [New].
type Package struct {
	configure []func(*Config)

	cfg   atomic.Pointer[Config]
	snap  atomic.Pointer[snapshot]
	mu    sync.Mutex // serializes loading and updating
	clock func() time.Time
}

// New returns the package. Each configure function changes the settings that
// Register read from the environment, before the list is loaded.
func New(configure ...func(*Config)) *Package {
	return &Package{configure: configure, clock: time.Now}
}

// Register reads the DISPOSABLE_EMAIL_* settings, loads the list (the stored
// one, else the bundled one), registers the package service and the
// disposable:update command, and the scheduled update when configured. It
// returns an error, which stops the application from starting, for an invalid
// setting or an unreadable stored list. It is safe to call more than once.
func (p *Package) Register(app *laravel.Registrar) error {
	cfg := configFromEnv(app.Env(), app.Config())
	for _, change := range p.configure {
		change(&cfg)
	}
	if err := cfg.validate(); err != nil {
		return err
	}

	p.mu.Lock()
	p.cfg.Store(&cfg)
	p.snap.Store(nil)
	_, err := p.loadLocked(context.Background(), false)
	p.mu.Unlock()
	if err != nil {
		return err
	}

	app.Services(p)
	app.Commands(&updateCommand{pkg: p})
	if cfg.UpdateSchedule != "" {
		app.Schedule(func(_ context.Context, s *schedule.Schedule) {
			_, _ = ScheduleUpdate(s, cfg.UpdateSchedule)
		})
	}

	return nil
}

// From returns the checker of the application that ctx carries, refreshed when
// another process updated the list. Like laravel.ServicesOf it panics when the
// application did not install the package.
func From(ctx context.Context) *Checker {
	return laravel.ServicesOf[*Package](ctx).Checker(ctx)
}

// Checker returns the current checker. It looks for a list updated by another
// process (the disposable:update command) at most every RefreshInterval, so it
// is cheap to call on every request. A failed refresh keeps the list in use.
func (p *Package) Checker(ctx context.Context) *Checker {
	s := p.snap.Load()
	cfg := p.cfg.Load()
	if s == nil || cfg == nil {
		return core.New(nil)
	}
	if p.clock().Sub(s.checked) < cfg.RefreshInterval {
		return s.checker
	}

	p.mu.Lock()
	defer p.mu.Unlock()
	// Someone else may have refreshed it while this call waited.
	if cur := p.snap.Load(); cur != s && p.clock().Sub(cur.checked) < cfg.RefreshInterval {
		return cur.checker
	}
	if next, err := p.loadLocked(ctx, true); err == nil {
		return next.checker
	} else {
		slog.WarnContext(ctx, "disposableemail: refreshing the list failed, keeping the current list", "error", err)
		// Keep the list in use and do not retry on every call.
		p.snap.Store(&snapshot{checker: s.checker, version: s.version, checked: p.clock()})
		return s.checker
	}
}

// Report describes a finished update.
type Report struct {
	// Domains is the number of domains fetched (before the whitelist and blacklist).
	Domains int
	// Path is the file the list was stored in.
	Path string
}

// Update fetches every source, stores the merged list in the storage file and
// refreshes the cache and the running checker. Nothing is changed when a source
// fails, so a bad update never leaves a partial list. The disposable:update
// command calls it; applications can call it too, for example from a job.
func (p *Package) Update(ctx context.Context) (Report, error) {
	cfg := p.cfg.Load()
	if cfg == nil {
		return Report{}, ErrNotRegistered
	}
	fetcher := cfg.Fetcher
	if fetcher == nil {
		client := cfg.HTTPClient
		if client == nil {
			client = &http.Client{Timeout: cfg.Timeout}
		}
		fetcher = core.HTTPFetcher{Client: client}
	}
	domains, err := core.FetchAll(ctx, fetcher, cfg.Sources)
	if err != nil {
		return Report{}, err
	}
	if err := core.SaveFile(cfg.Storage, domains); err != nil {
		return Report{}, fmt.Errorf("could not write to storage (%s): %w", cfg.Storage, err)
	}

	p.mu.Lock()
	defer p.mu.Unlock()
	p.cacheForget(ctx, cfg)
	if _, err := p.loadLocked(ctx, true); err != nil {
		return Report{}, err
	}

	return Report{Domains: len(domains), Path: cfg.Storage}, nil
}

// Flush removes the stored list and the cached copy, so the bundled list is
// used again, and reloads the checker.
func (p *Package) Flush(ctx context.Context) error {
	cfg := p.cfg.Load()
	if cfg == nil {
		return ErrNotRegistered
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if err := core.RemoveFile(cfg.Storage); err != nil {
		return err
	}
	p.cacheForget(ctx, cfg)
	_, err := p.loadLocked(ctx, true)

	return err
}

// ScheduleUpdate adds disposable:update to a scheduler with a frequency:
// "hourly", "daily", "weekly", "monthly" or a cron expression. It is what
// DISPOSABLE_EMAIL_UPDATE_SCHEDULE uses; call it yourself from the application's
// schedule to choose the time, or to run it with more options:
//
//	disposableemail.ScheduleUpdate(s, "30 3 * * *")
func ScheduleUpdate(s *schedule.Schedule, frequency string) (*schedule.Task, error) {
	task := s.Command(updateCommandName)
	switch strings.ToLower(strings.TrimSpace(frequency)) {
	case "hourly":
		return task.Hourly(), nil
	case "daily":
		return task.Daily(), nil
	case "weekly":
		return task.Weekly(), nil
	case "monthly":
		return task.Monthly(), nil
	case "":
		return task, errors.New("disposableemail: empty schedule frequency")
	default:
		return task.Cron(strings.TrimSpace(frequency)), nil
	}
}

// loadLocked builds a snapshot from the cache (when enabled and useCache), else
// the storage file, else the bundled list, and publishes it. p.mu must be held.
func (p *Package) loadLocked(ctx context.Context, useCache bool) (*snapshot, error) {
	cfg := p.cfg.Load()
	now := p.clock()
	prev := p.snap.Load()

	var (
		list    []string
		version string
		err     error
	)
	cached := useCache && cfg.CacheEnabled
	if cached {
		// An unchanged list keeps the current checker: skip the rebuild.
		if v, ok := p.cacheVersion(ctx, cfg); ok && prev != nil && prev.version == v {
			next := &snapshot{checker: prev.checker, version: v, checked: now}
			p.snap.Store(next)
			return next, nil
		}
		list, version = p.cacheLoad(ctx, cfg)
	}
	if list == nil {
		// An unchanged stored list keeps the current checker: skip the rebuild.
		if v := storageVersion(cfg.Storage); prev != nil && prev.version == v {
			next := &snapshot{checker: prev.checker, version: v, checked: now}
			p.snap.Store(next)
			return next, nil
		}
		if list, err = core.Load(cfg.Storage); err != nil {
			return nil, fmt.Errorf("disposableemail: reading %s: %w", cfg.Storage, err)
		}
		version = storageVersion(cfg.Storage)
		if cached {
			version = p.cacheStore(ctx, cfg, list, version)
		}
	}

	next := &snapshot{checker: p.build(cfg, list), version: version, checked: now}
	p.snap.Store(next)

	return next, nil
}

func (p *Package) build(cfg *Config, list []string) *core.Checker {
	opts := []core.Option{
		core.WithWhitelist(cfg.Whitelist...),
		core.WithBlacklist(cfg.Blacklist...),
		core.WithIncludeSubdomains(cfg.IncludeSubdomains),
	}
	if cfg.MXResolver != nil {
		opts = append(opts, core.WithMXResolver(cfg.MXResolver))
	}

	return core.New(list, opts...)
}

// storageVersion identifies the storage file by modification time and size, or
// "bundled" when there is none.
func storageVersion(path string) string {
	st, err := os.Stat(path)
	if err != nil {
		return "bundled"
	}

	return "file:" + strconv.FormatInt(st.ModTime().UnixNano(), 10) + ":" + strconv.FormatInt(st.Size(), 10)
}

func (c *Config) validate() error {
	if c.Storage == "" {
		return errors.New("disposableemail: DISPOSABLE_EMAIL_STORAGE must not be empty")
	}
	if c.CacheEnabled && c.CacheKey == "" {
		return errors.New("disposableemail: DISPOSABLE_EMAIL_CACHE_KEY must not be empty")
	}
	if c.CacheTTL <= 0 {
		return errors.New("disposableemail: DISPOSABLE_EMAIL_CACHE_TTL must be positive")
	}
	if c.RefreshInterval < 0 {
		return errors.New("disposableemail: DISPOSABLE_EMAIL_REFRESH must not be negative")
	}
	if c.Timeout <= 0 {
		return errors.New("disposableemail: DISPOSABLE_EMAIL_TIMEOUT must be positive")
	}

	return nil
}

func configFromEnv(env *config.Env, cfg *config.Config) Config {
	seconds := func(name string, fallback int) time.Duration {
		return time.Duration(env.Int(name, fallback)) * time.Second
	}
	sources := env.List("DISPOSABLE_EMAIL_SOURCES")
	if len(sources) == 0 {
		sources = []string{DefaultSource}
	}
	storage := "storage/framework/disposable_domains.json"
	if cfg != nil {
		storage = cfg.App.StoragePath("framework", "disposable_domains.json")
	}

	return Config{
		Sources:           sources,
		Storage:           env.String("DISPOSABLE_EMAIL_STORAGE", storage),
		Whitelist:         env.List("DISPOSABLE_EMAIL_WHITELIST"),
		Blacklist:         env.List("DISPOSABLE_EMAIL_BLACKLIST"),
		IncludeSubdomains: env.Bool("DISPOSABLE_EMAIL_INCLUDE_SUBDOMAINS", false),
		CacheEnabled:      env.Bool("DISPOSABLE_EMAIL_CACHE", true),
		CacheStore:        env.String("DISPOSABLE_EMAIL_CACHE_STORE", "default"),
		CacheKey:          env.String("DISPOSABLE_EMAIL_CACHE_KEY", "disposable_email:domains"),
		CacheTTL:          seconds("DISPOSABLE_EMAIL_CACHE_TTL", 86400),
		RefreshInterval:   seconds("DISPOSABLE_EMAIL_REFRESH", 300),
		UpdateSchedule:    strings.TrimSpace(env.String("DISPOSABLE_EMAIL_UPDATE_SCHEDULE", "")),
		Timeout:           seconds("DISPOSABLE_EMAIL_TIMEOUT", 30),
	}
}
