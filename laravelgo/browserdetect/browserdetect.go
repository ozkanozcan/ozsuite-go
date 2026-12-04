// Package browserdetect adds browser, platform, engine and device detection to
// Laravel Go applications.
//
// It is a thin adapter over the framework-independent core module
// github.com/ozkanozcan/ozsuite-go/browserdetect: it reads the settings from
// the environment, builds a parser, registers it as a service, detects the
// browser once per request in a web middleware, adds template functions to
// every view and adds the browser-detect:parse command. It is a community
// package, not an official Laravel package, and the counterpart of the PHP
// package hisorange/browser-detect.
//
// Install it in bootstrap/app.go:
//
//	Packages: []laravel.Package{browserdetect.New()},
//
// then in a handler:
//
//	if browserdetect.Detect(r).IsMobile { ... }
//
// and in a template:
//
//	{{if isMobile}}...{{else if isTablet}}...{{else}}...{{end}}
package browserdetect

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"html/template"
	"sync/atomic"
	"time"

	core "github.com/ozkanozcan/ozsuite-go/browserdetect"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/console"
	"go.laravel.com/web"
)

// Types of the core module, re-exported so applications import one package.
type (
	// Detection is what the parser found out about one User-Agent.
	Detection = core.Detection
	// Parser detects browser, platform, engine and device.
	Parser = core.Parser
	// Option changes the parser's configuration.
	Option = core.Option
)

// ErrUnknownKey means a result key such as "isBot" does not exist.
var ErrUnknownKey = core.ErrUnknownKey

// ErrNotRegistered means the package was not installed.
var ErrNotRegistered = errors.New("browserdetect: the package is not registered")

// Config is the package's settings, read from the environment by Register.
type Config struct {
	// Cache keeps parsed results in memory (BROWSER_DETECT_CACHE).
	Cache bool
	// CacheInterval is how long a result stays cached
	// (BROWSER_DETECT_CACHE_INTERVAL, in seconds).
	CacheInterval time.Duration
	// CacheMaxEntries is the cache capacity (BROWSER_DETECT_CACHE_MAX_ENTRIES).
	CacheMaxEntries int
	// MaxHeaderLength is the byte length where the User-Agent is cut off
	// (BROWSER_DETECT_MAX_HEADER_LENGTH).
	MaxHeaderLength int
}

// ParserConfig returns the core configuration for these settings.
func (c Config) ParserConfig() core.Config {
	return core.Config{
		Cache:           c.Cache,
		CacheInterval:   c.CacheInterval,
		CacheMaxEntries: c.CacheMaxEntries,
		MaxHeaderLength: c.MaxHeaderLength,
	}
}

func configFromEnv(env *config.Env) Config {
	return Config{
		Cache:           env.Bool("BROWSER_DETECT_CACHE", true),
		CacheInterval:   time.Duration(env.Int("BROWSER_DETECT_CACHE_INTERVAL", 10080)) * time.Second,
		CacheMaxEntries: env.Int("BROWSER_DETECT_CACHE_MAX_ENTRIES", core.DefaultCacheMaxEntries),
		MaxHeaderLength: env.Int("BROWSER_DETECT_MAX_HEADER_LENGTH", core.DefaultMaxHeaderLength),
	}
}

// Package installs browser detection in a Laravel Go application. Create it
// with [New].
type Package struct {
	configure []func(*Config)
	state     atomic.Pointer[state]
}

type state struct {
	parser *Parser
	cfg    Config
}

// New returns the package. Each configure function changes the settings that
// Register read from the environment, before the parser is built.
func New(configure ...func(*Config)) *Package {
	return &Package{configure: configure}
}

// Register reads the BROWSER_DETECT_* settings, applies the configure
// functions, builds the parser and registers the package as a service, a web
// middleware, the template functions and the browser-detect:parse command. It
// returns an error, which stops the application from starting, when the
// bundled detection data cannot be loaded. It is safe to call more than once.
func (p *Package) Register(app *laravel.Registrar) error {
	cfg := configFromEnv(app.Env())
	for _, change := range p.configure {
		if change != nil {
			change(&cfg)
		}
	}

	parser, err := core.New(core.WithConfig(cfg.ParserConfig()))
	if err != nil {
		return err
	}
	p.state.Store(&state{parser: parser, cfg: cfg})

	app.Services(p)
	app.Middleware(func(m *laravel.Middleware) { m.Web.Append(web.MiddlewareFunc(detectOnce)) })
	app.ViewFuncs(viewFuncs)
	app.Commands(&parseCommand{pkg: p})

	return nil
}

// Parser returns the parser built by Register, or nil before that.
func (p *Package) Parser() *Parser {
	if s := p.state.Load(); s != nil {
		return s.parser
	}

	return nil
}

// Config returns the settings in use.
func (p *Package) Config() Config {
	if s := p.state.Load(); s != nil {
		return s.cfg
	}

	return Config{}
}

// From returns the parser of the application that ctx carries. Like
// laravel.ServicesOf it panics when the application did not install the
// package.
func From(ctx context.Context) *Parser {
	return laravel.ServicesOf[*Package](ctx).Parser()
}

// Detect returns the detection of a request: the Browser facade of the PHP
// package. Inside the web middleware group the middleware has already done the
// work; elsewhere the request's User-Agent is parsed, and the parser's cache
// makes that cheap. A request without a User-Agent is an unknown desktop. It
// panics, like [From], when the package is not installed.
func Detect(r *web.Request) *Detection {
	if d, ok := r.Context().Value(detectionKey{}).(*Detection); ok {
		return d
	}

	return From(r).Parse(r.UserAgent())
}

// detectionKey carries the request's detection to the view functions.
type detectionKey struct{}

// detectOnce is the web middleware that detects the browser once per request
// and keeps the result for the rest of it. A view function receives only a
// context, so it reads the detection from there.
func detectOnce(r *web.Request, next web.Next) *web.Response {
	return next(r.WithContext(context.WithValue(r.Context(), detectionKey{}, Detect(r))))
}

// viewFuncs returns the template functions. Laravel also calls it at startup
// with an empty context to learn the names, so the functions read their
// context only when a view calls them. Outside the web middleware group every
// question answers "no", like a visitor nothing is known about.
func viewFuncs(ctx context.Context) template.FuncMap {
	current := func() *Detection {
		if d, ok := ctx.Value(detectionKey{}).(*Detection); ok {
			return d
		}

		return &Detection{}
	}

	check := func(get func(*Detection) bool) func() bool {
		return func() bool { return get(current()) }
	}

	return template.FuncMap{
		// browser() is the whole result; browser "isBot" one value.
		"browser": func(key ...string) (any, error) {
			if len(key) == 0 {
				return current(), nil
			}
			if len(key) > 1 {
				return nil, fmt.Errorf("browser takes at most one key, got %d", len(key))
			}

			return current().Get(key[0])
		},
		"deviceType": func() string { return current().DeviceType() },
		"isIEVersion": func(version int, operator ...string) bool {
			op := "="
			if len(operator) > 0 {
				op = operator[0]
			}

			return current().IsIEVersion(version, op)
		},
		"isMobile":  check(func(d *Detection) bool { return d.IsMobile }),
		"isTablet":  check(func(d *Detection) bool { return d.IsTablet }),
		"isDesktop": check(func(d *Detection) bool { return d.IsDesktop }),
		"isBot":     check(func(d *Detection) bool { return d.IsBot }),
		"isChrome":  check(func(d *Detection) bool { return d.IsChrome }),
		"isFirefox": check(func(d *Detection) bool { return d.IsFirefox }),
		"isOpera":   check(func(d *Detection) bool { return d.IsOpera }),
		"isSafari":  check(func(d *Detection) bool { return d.IsSafari }),
		"isEdge":    check(func(d *Detection) bool { return d.IsEdge }),
		"isIE":      check(func(d *Detection) bool { return d.IsIE }),
		"isInApp":   check(func(d *Detection) bool { return d.IsInApp }),
		"isWindows": check(func(d *Detection) bool { return d.IsWindows }),
		"isLinux":   check(func(d *Detection) bool { return d.IsLinux }),
		"isMac":     check(func(d *Detection) bool { return d.IsMac }),
		"isAndroid": check(func(d *Detection) bool { return d.IsAndroid }),
	}
}

// parseCommand is browser-detect:parse: it shows what the parser finds in a
// User-Agent.
type parseCommand struct {
	pkg   *Package
	agent string
}

// Name implements laravel.Command.
func (*parseCommand) Name() string { return "browser-detect:parse" }

// Description implements laravel.Command.
func (*parseCommand) Description() string {
	return "Show what the parser finds in a User-Agent, to check a rule or debug a report"
}

// Flags implements the optional flags interface of laravel.Command.
func (c *parseCommand) Flags(flags *flag.FlagSet) {
	flags.StringVar(&c.agent, "agent", "", "The User-Agent string, quoted")
}

// Run implements laravel.Command.
func (c *parseCommand) Run(_ context.Context, out *console.Console) error {
	parser := c.pkg.Parser()
	if parser == nil {
		return ErrNotRegistered
	}
	if c.agent == "" {
		return errors.New("pass the User-Agent with --agent=\"...\"")
	}

	d := parser.Parse(c.agent)
	yes := func(v bool) string {
		if v {
			return "yes"
		}

		return "no"
	}

	out.Table([]string{"Property", "Value"}, [][]string{
		{"Device type", d.DeviceType()},
		{"Browser", d.BrowserName},
		{"Browser family", d.BrowserFamily},
		{"Browser engine", d.BrowserEngine},
		{"Platform", d.PlatformName},
		{"Platform family", d.PlatformFamily},
		{"Device", d.DeviceFamily + " " + d.DeviceModel},
		{"Bot", yes(d.IsBot)},
		{"In-app", yes(d.IsInApp)},
	})

	return nil
}
