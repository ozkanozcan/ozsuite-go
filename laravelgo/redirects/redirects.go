// Package redirects turns the 404 responses of a Laravel Go application into
// redirects.
//
// It is a thin adapter over the framework-independent core module
// github.com/ozkanozcan/ozsuite-go/redirects: it reads the settings from the
// environment, builds the rule source and the Redirector, registers the
// Redirector as a service and installs a global middleware. The middleware
// lets the request run and, when the response is a 404 to a GET or HEAD
// request and a rule matches, replaces it with the rule's redirect. It is a
// community package, not an official Laravel package.
//
// Install it in bootstrap/app.go and give it the rules:
//
//	Packages: []laravel.Package{redirects.New(func(cfg *redirects.Config) {
//		cfg.Rules = append(cfg.Rules, redirects.Rule{From: "/old", To: "/new"})
//	})},
//
// then reach the Redirector from any context with [From].
package redirects

import (
	"context"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"sync/atomic"

	core "github.com/ozkanozcan/ozsuite-go/redirects"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/web"
)

// Types of the core module, re-exported so applications import one package.
type (
	// Rule maps one old path to a new location.
	Rule = core.Rule
	// Source looks up the active rule of a path.
	Source = core.Source
	// HitCounter is an optional interface of a Source that counts redirects.
	HitCounter = core.HitCounter
	// MemorySource is the in-memory Source.
	MemorySource = core.MemorySource
	// Recorder keeps track of the URLs that are missing.
	Recorder = core.Recorder
	// MemoryRecorder is the in-memory Recorder.
	MemoryRecorder = core.MemoryRecorder
	// Miss describes a 404 that no rule handled.
	Miss = core.Miss
	// Redirector decides whether a 404 becomes a redirect.
	Redirector = core.Redirector
	// Redirect is the answer for a request: Location and status Code.
	Redirect = core.Redirect
	// Pattern is a compiled rule From with parameters and wildcards.
	Pattern = core.Pattern
	// LoopError is returned by FindLoop when a chain of rules loops.
	LoopError = core.LoopError
)

// Errors of the core module, for errors.Is.
const (
	// ErrInvalidConfig wraps every configuration error.
	ErrInvalidConfig = core.ErrInvalidConfig
	// ErrMissingField means a required rule field is empty.
	ErrMissingField = core.ErrMissingField
	// ErrInvalidSource means a rule's From can never match a request.
	ErrInvalidSource = core.ErrInvalidSource
	// ErrUnsafeTarget means a rule's To is not a path or an http(s) URL.
	ErrUnsafeTarget = core.ErrUnsafeTarget
	// ErrTooLong means a value is longer than the allowed length.
	ErrTooLong = core.ErrTooLong
	// ErrInvalidCode means the status code is not one the package sends.
	ErrInvalidCode = core.ErrInvalidCode
	// ErrCircular means a rule points at its own path.
	ErrCircular = core.ErrCircular
	// ErrInvalidPattern means a rule has malformed braces or a misplaced parameter.
	ErrInvalidPattern = core.ErrInvalidPattern
	// ErrDuplicateParam means a parameter name is used twice in From.
	ErrDuplicateParam = core.ErrDuplicateParam
	// ErrUnknownParam means To uses a placeholder that From does not define.
	ErrUnknownParam = core.ErrUnknownParam
	// ErrLoop means following the rules leads back to a path already seen.
	ErrLoop = core.ErrLoop
)

// Status codes.
const (
	// CodeGone answers "410 Gone" instead of redirecting.
	CodeGone = core.CodeGone
)

// NewMemorySource returns an in-memory source holding rules.
func NewMemorySource(rules ...Rule) (*MemorySource, error) { return core.NewMemorySource(rules...) }

// NewMemoryRecorder returns an in-memory recorder holding at most max paths.
func NewMemoryRecorder(max int) *MemoryRecorder { return core.NewMemoryRecorder(max) }

// FindLoop reports a redirect loop that adding the rule from to to would
// create among the active rules of src.
func FindLoop(ctx context.Context, src Source, from, to string) error {
	return core.FindLoop(ctx, src, from, to)
}

// ParsePattern compiles a rule From with {name}, {name?}, {name*} and * syntax.
func ParsePattern(from string) (*Pattern, error) { return core.ParsePattern(from) }

// ExpandTarget substitutes the {name} placeholders of a rule target with
// URL-escaped parameter values.
func ExpandTarget(to string, params map[string]string) (string, error) {
	return core.ExpandTarget(to, params)
}

// ValidateRule checks a rule before it is stored.
func ValidateRule(from, to string, code int) error { return core.ValidateRule(from, to, code) }

// Config is the package's settings. Register reads the core settings from the
// environment, then the configure functions change them.
type Config struct {
	core.Config

	// Rules are the redirect rules. Register stores them in a MemorySource.
	// Use either Rules or Source.
	Rules []Rule
	// Source replaces the built-in MemorySource, for rules kept in a database
	// or elsewhere. It must not be combined with Rules.
	Source Source
	// Recorder keeps the missing URLs. Nil records nothing (see LogMissing).
	Recorder Recorder
	// Logger receives the warnings. Nil means slog.Default.
	Logger *slog.Logger
}

// Package installs the redirects in a Laravel Go application. Create it with [New].
type Package struct {
	configure  []func(*Config)
	redirector atomic.Pointer[core.Redirector]
	source     atomic.Pointer[sourceBox]
}

type sourceBox struct{ src Source }

// New returns the package. Each configure function changes the settings that
// Register read from the environment, before the Redirector is built.
func New(configure ...func(*Config)) *Package {
	return &Package{configure: configure}
}

// Register reads the REDIRECT_404_* settings (the trigger statuses come from
// REDIRECT_404_STATUS_CODES and REDIRECT_404_ALL_ERRORS), applies the configure functions,
// builds the Redirector, registers the package as a service and, unless
// REDIRECT_404_ENABLED is false, adds the [Middleware] to the global
// middleware. It returns an error, which stops the application from starting,
// when a rule or a setting is invalid. It is safe to call more than once.
func (p *Package) Register(app *laravel.Registrar) error {
	cfg, err := configFromEnv(app.Env())
	if err != nil {
		return err
	}
	for _, change := range p.configure {
		change(&cfg)
	}

	src := cfg.Source
	switch {
	case src != nil && len(cfg.Rules) > 0:
		return fmt.Errorf("%w: set either Rules or Source, not both", ErrInvalidConfig)
	case src == nil:
		mem, err := core.NewMemorySource(cfg.Rules...)
		if err != nil {
			return err
		}
		src = mem
	}

	opts := []core.Option{}
	if cfg.Recorder != nil {
		opts = append(opts, core.WithRecorder(cfg.Recorder))
	}
	if cfg.Logger != nil {
		opts = append(opts, core.WithLogger(cfg.Logger))
	}
	r, err := core.New(cfg.Config, src, opts...)
	if err != nil {
		return err
	}
	p.redirector.Store(r)
	p.source.Store(&sourceBox{src: src})

	app.Services(p)
	if !cfg.Disabled {
		mw := Middleware{Redirector: r}
		app.Middleware(func(m *laravel.Middleware) {
			m.Global.Remove(mw)
			m.Global.Append(mw)
		})
	}

	return nil
}

// Redirector returns the Redirector built by Register, or nil before that.
func (p *Package) Redirector() *Redirector { return p.redirector.Load() }

// Source returns the rule source in use, or nil before Register. It is the
// *MemorySource built from Config.Rules unless Config.Source was set.
func (p *Package) Source() Source {
	if b := p.source.Load(); b != nil {
		return b.src
	}

	return nil
}

// From returns the Redirector of the application that ctx carries. Like
// laravel.ServicesOf it panics when the application did not install the package.
func From(ctx context.Context) *Redirector {
	return laravel.ServicesOf[*Package](ctx).Redirector()
}

// Middleware is the global middleware that turns a 404 into a redirect. The
// package installs it; an application may remove it again in bootstrap/app.go
// with m.Remove(redirects.Middleware{}) and place it on its own routes.
type Middleware struct {
	// Redirector decides what to do with a 404.
	Redirector *Redirector
}

// Handle runs the rest of the application first. A response to a GET or HEAD
// request whose status triggers a lookup (404 unless configured otherwise, see
// Config.RedirectStatusCodes) is replaced by the redirect of the matching rule (or a 410),
// anything else is returned unchanged. The query string is not carried over.
func (m Middleware) Handle(r *web.Request, next web.Next) *web.Response {
	res := next(r)
	if m.Redirector == nil || !m.Redirector.ShouldRedirect(res.Status) {
		return res
	}

	red, ok := m.Redirector.Resolve(r.Context(), core.Miss{
		Path:      r.URL.Path,
		Method:    r.Method,
		Referer:   r.Referer(),
		UserAgent: r.UserAgent(),
		IP:        r.IP(),
		Status:    res.Status,
	})
	if !ok {
		return res
	}
	if red.Code == core.CodeGone {
		return web.Abort(core.CodeGone)
	}

	return web.Redirect(red.Location).WithStatus(red.Code)
}

func configFromEnv(env *config.Env) (Config, error) {
	cfg := Config{Config: core.Config{
		Disabled:          !env.Bool("REDIRECT_404_ENABLED", true),
		LogMissing:        env.Bool("REDIRECT_404_LOG_MISSING", true),
		LogChannel:        env.String("REDIRECT_404_LOG_CHANNEL", "daily"),
		DefaultCode:       env.Int("REDIRECT_404_DEFAULT_CODE", core.DefaultCode),
		RedirectAllErrors: env.Bool("REDIRECT_404_ALL_ERRORS", false),
	}}
	if patterns := env.List("REDIRECT_404_IGNORE_PATTERNS"); len(patterns) > 0 {
		cfg.IgnorePatterns = patterns
	}
	for _, raw := range env.List("REDIRECT_404_STATUS_CODES") {
		code, err := strconv.Atoi(strings.TrimSpace(raw))
		if err != nil {
			return cfg, fmt.Errorf("%w: REDIRECT_404_STATUS_CODES has %q, use a comma-separated list of 400 to 599", ErrInvalidConfig, raw)
		}
		cfg.RedirectStatusCodes = append(cfg.RedirectStatusCodes, code)
	}

	return cfg, nil
}
