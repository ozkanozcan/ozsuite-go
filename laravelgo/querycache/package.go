// Package querycache is the Laravel Go adapter of the querycache core module
// (github.com/ozkanozcan/ozsuite-go/querycache): cache the results of model
// queries in the framework cache with CacheFor, CacheForever, tags, prefixes,
// a cache store of your choice, Flush, automatic flushing when a model is
// written, and DontCache.
//
// It is a community package, not an official Laravel package. It corresponds
// to the PHP package rennokki/laravel-eloquent-query-cache.
//
// Install it in bootstrap/app.go to read the QUERY_CACHE_* defaults from the
// environment, and name the models whose cache is flushed when they are
// written:
//
//	Packages: []laravel.Package{
//		querycache.New(querycache.Observe[Post](), querycache.Observe[Comment]()),
//	},
//
// Then cache a query:
//
//	posts, err := querycache.From(model.Query[Post]().WhereEq("published", true)).
//		CacheFor(querycache.Minutes(10)).
//		Get(ctx)
//
// The package does not need to be installed for cached queries to work:
// without it the defaults of [DefaultConfig] apply and nothing flushes on its
// own.
package querycache

import (
	"context"
	"fmt"
	"time"

	core "github.com/ozkanozcan/ozsuite-go/querycache"
	laravel "go.laravel.com"
	"go.laravel.com/model"
)

// Types and functions of the core module, re-exported so applications import
// one package.
type (
	// Lifetime says how long a result stays cached.
	Lifetime = core.Lifetime
	// Backend is a cache that keeps strings by key.
	Backend = core.Backend
	// Key holds the parts of a query that make its cache key.
	Key = core.Key
	// Cache holds caching options and a Backend, for use without a model.
	Cache = core.Cache
)

// DefaultPrefix is the default key prefix.
const DefaultPrefix = core.DefaultPrefix

// Lifetimes.
var (
	// For keeps a result for a duration.
	For = core.For
	// Seconds keeps a result for n seconds.
	Seconds = core.Seconds
	// Minutes keeps a result for n minutes.
	Minutes = core.Minutes
	// Hours keeps a result for n hours.
	Hours = core.Hours
	// Days keeps a result for n days.
	Days = core.Days
	// Until keeps a result until a moment.
	Until = core.Until
	// Forever keeps a result until its tags are flushed.
	Forever = core.Forever
)

// Option changes the [Package].
type Option func(*Package)

// Configure changes the configuration after it is read from the environment:
//
//	querycache.New(querycache.Configure(func(c *querycache.Config) { c.Prefix = "app" }))
func Configure(configure func(*Config)) Option {
	return func(p *Package) { p.configure = append(p.configure, configure) }
}

// Observe flushes the cache of M after a row of M is created, updated or
// deleted: the counterpart of static $flushCacheOnUpdate = true and the
// FlushQueryCacheObserver. It flushes the tags of [Invalidator], or the base
// tags of M.
//
// Writes through a query (model.Query[Post]().Delete, InsertMany, Upsert)
// dispatch no model events: call [FlushModel] or [Flush] after them.
func Observe[M any]() Option {
	return func(p *Package) {
		p.listeners = append(p.listeners,
			laravel.Listen(func(ctx context.Context, e model.Created[M]) error {
				_, err := FlushModel(ctx, e.Model)
				return err
			}),
			laravel.Listen(func(ctx context.Context, e model.Updated[M]) error {
				_, err := FlushModel(ctx, e.Model)
				return err
			}),
			laravel.Listen(func(ctx context.Context, e model.Deleted[M]) error {
				_, err := FlushModel(ctx, e.Model)
				return err
			}),
		)
	}
}

// Package installs the query cache configuration, the query-cache:flush
// command and the model observers. Add it to laravel.Options.Packages.
type Package struct {
	configure []func(*Config)
	listeners []laravel.Listener
}

// New returns the package.
func New(options ...Option) *Package {
	p := &Package{}
	for _, option := range options {
		option(p)
	}
	return p
}

// Register reads the QUERY_CACHE_* environment variables, applies the
// [Configure] functions, checks the result and registers the Service, the
// command and the observers. An invalid value (a bad number, a negative TTL)
// returns an error, so the application refuses to start.
func (p *Package) Register(app *laravel.Registrar) error {
	env := app.Env()
	cfg := Config{
		Enabled:  env.Bool("QUERY_CACHE_ENABLED", true),
		Store:    env.String("QUERY_CACHE_STORE", ""),
		Prefix:   env.String("QUERY_CACHE_PREFIX", DefaultPrefix),
		TTL:      time.Duration(env.Int("QUERY_CACHE_TTL", 0)) * time.Second,
		PlainKey: env.Bool("QUERY_CACHE_PLAIN_KEY", false),
	}
	if err := env.Err(); err != nil {
		return fmt.Errorf("querycache: %w", err)
	}
	for _, configure := range p.configure {
		configure(&cfg)
	}
	if err := cfg.validate(); err != nil {
		return fmt.Errorf("querycache: %w", err)
	}

	app.Services(&Service{Config: cfg})
	app.Commands(&flushCommand{})
	app.Listeners(p.listeners...)
	return nil
}
