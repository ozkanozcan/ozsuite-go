// Package xssprotection is the Laravel Go adapter of the xssprotection core
// module (github.com/ozkanozcan/ozsuite-go/xssprotection): a middleware that
// sanitizes request input against cross-site scripting. It is the Laravel Go
// counterpart of the PHP package protonemedia/laravel-xss-protection.
//
// It is a community package, not an official Laravel package. The sanitizing
// is done by the purifier module (github.com/ozkanozcan/ozsuite-go/purifier),
// which wraps github.com/microcosm-cc/bluemonday. This module reads the
// settings from the environment, builds the [Protector], registers it as a
// service and offers the [CleanInput] middleware and the [MaliciousInputFound]
// event.
//
// Install it in bootstrap/app.go:
//
//	Packages: []laravel.Package{xssprotection.New()},
//
// then put the middleware on the routes that take user input:
//
//	route.Post("/account", accounts.Store).Middleware(xssprotection.CleanInput{})
//
// or turn on XSS_PROTECTION_GLOBAL=true to run it on every web and API route.
package xssprotection

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"

	core "github.com/ozkanozcan/ozsuite-go/xssprotection"
	laravel "go.laravel.com"
	"go.laravel.com/web"
)

// Types and helpers of the core module, re-exported so applications import
// one package.
type (
	// Protector cleans input values.
	Protector = core.Protector
	// Result lists what Protector.CleanMap found.
	Result = core.Result
)

// ErrInvalidConfig wraps every configuration error.
var ErrInvalidConfig = core.ErrInvalidConfig

// DefaultBladeEchoTags are the Blade echo delimiters removed by default.
func DefaultBladeEchoTags() [][2]string { return core.DefaultBladeEchoTags() }

// KeyMatches reports whether a dot path matches a skip key pattern.
func KeyMatches(pattern, key string) bool { return core.KeyMatches(pattern, key) }

// DefaultUploadPeekBytes is how much of a multipart body is inspected for file
// uploads when [Config.AllowFileUploads] is false.
const DefaultUploadPeekBytes = 1 << 20

// Config is the package's settings. Register reads them from the environment,
// then applies the configure functions given to [New].
type Config struct {
	// AllowFileUploads lets multipart requests with files through
	// (XSS_PROTECTION_ALLOW_FILE_UPLOADS, default true). When false, a
	// request that uploads a file is rejected with status 403.
	AllowFileUploads bool
	// AllowBladeEchoes leaves Blade echo statements such as {{ $name }} in
	// the input (XSS_PROTECTION_ALLOW_BLADE_ECHOES, default false).
	AllowBladeEchoes bool
	// CompletelyReplace turns a malicious value into nil; when false only
	// the malicious part is removed (XSS_PROTECTION_COMPLETELY_REPLACE,
	// default true).
	CompletelyReplace bool
	// Terminate answers a request that has malicious input with status 403
	// instead of cleaning it (XSS_PROTECTION_TERMINATE, default false).
	Terminate bool
	// DispatchEvent dispatches [MaliciousInputFound] when malicious input is
	// found (XSS_PROTECTION_DISPATCH_EVENT, default false).
	DispatchEvent bool
	// Profile is the purifier profile that cleans the input
	// (XSS_PROTECTION_PROFILE). Empty means the purifier's default profile.
	Profile string
	// EvilTags are tags removed on top of what the profile removes
	// (XSS_PROTECTION_EVIL_TAGS, comma separated).
	EvilTags []string
	// EvilAttributes are attributes removed from every tag
	// (XSS_PROTECTION_EVIL_ATTRIBUTES, comma separated).
	EvilAttributes []string
	// BladeEchoTags are the opening and closing delimiters of the echo
	// statements that are removed. Set in code only. Default
	// [DefaultBladeEchoTags].
	BladeEchoTags [][2]string
	// SkipKeys are input keys that are never cleaned, as dot paths with "*"
	// wildcards: "password", "profile.bio", "rows.*.html"
	// (XSS_PROTECTION_SKIP_KEYS, comma separated).
	SkipKeys []string
	// SkipPaths are request paths the middleware skips, as [web.Request.Is]
	// patterns: "admin/*" (XSS_PROTECTION_SKIP_PATHS, comma separated).
	SkipPaths []string
	// SkipRoutes are route names the middleware skips, as
	// [web.Request.RouteIs] patterns: "admin.*" (XSS_PROTECTION_SKIP_ROUTES,
	// comma separated).
	SkipRoutes []string
	// Global adds the middleware to the web and API stacks of the
	// application (XSS_PROTECTION_GLOBAL, default false).
	Global bool
	// UploadPeekBytes is how much of a multipart body is read to look for
	// file uploads when AllowFileUploads is false
	// (XSS_PROTECTION_UPLOAD_PEEK_BYTES, default [DefaultUploadPeekBytes]).
	UploadPeekBytes int

	skipWhen    []func(*web.Request) bool
	skipKeyWhen []func(key string, value any, r *web.Request) bool
}

// SkipWhen adds a function that makes the middleware skip a request when it
// returns true. It is skipWhen of the PHP package.
//
//	cfg.SkipWhen(func(r *web.Request) bool { return r.Is("webhooks/*") })
func (c *Config) SkipWhen(skip func(r *web.Request) bool) {
	if skip != nil {
		c.skipWhen = append(c.skipWhen, skip)
	}
}

// SkipKeyWhen adds a function that makes the middleware skip an input key
// when it returns true. It sees the key as a dot path, the value and the
// request. It is skipKeyWhen of the PHP package.
//
//	cfg.SkipKeyWhen(func(key string, value any, r *web.Request) bool {
//		return key == "password" || key == "password_confirmation"
//	})
func (c *Config) SkipKeyWhen(skip func(key string, value any, r *web.Request) bool) {
	if skip != nil {
		c.skipKeyWhen = append(c.skipKeyWhen, skip)
	}
}

// Package installs the XSS protection in a Laravel Go application. Create it
// with [New].
type Package struct {
	configure []func(*Config)
	state     atomic.Pointer[state]
}

type state struct {
	cfg       Config
	protector *core.Protector
}

// New returns the package. Each configure function changes the settings that
// Register read from the environment, before the [Protector] is built:
//
//	xssprotection.New(func(cfg *xssprotection.Config) {
//		cfg.SkipKeys = append(cfg.SkipKeys, "password", "password_confirmation")
//		cfg.SkipWhen(func(r *web.Request) bool { return r.Is("admin/*") })
//	})
func New(configure ...func(*Config)) *Package {
	return &Package{configure: configure}
}

// Register reads the XSS_PROTECTION_* settings, applies the configure
// functions, builds the Protector and registers the package service. It
// returns an error, which stops the application from starting, when a setting
// is invalid. It is safe to call more than once.
func (p *Package) Register(app *laravel.Registrar) error {
	env := app.Env()
	cfg := Config{
		AllowFileUploads:  env.Bool("XSS_PROTECTION_ALLOW_FILE_UPLOADS", true),
		AllowBladeEchoes:  env.Bool("XSS_PROTECTION_ALLOW_BLADE_ECHOES", false),
		CompletelyReplace: env.Bool("XSS_PROTECTION_COMPLETELY_REPLACE", true),
		Terminate:         env.Bool("XSS_PROTECTION_TERMINATE", false),
		DispatchEvent:     env.Bool("XSS_PROTECTION_DISPATCH_EVENT", false),
		Profile:           env.String("XSS_PROTECTION_PROFILE", ""),
		EvilTags:          env.List("XSS_PROTECTION_EVIL_TAGS"),
		EvilAttributes:    env.List("XSS_PROTECTION_EVIL_ATTRIBUTES"),
		BladeEchoTags:     core.DefaultBladeEchoTags(),
		SkipKeys:          env.List("XSS_PROTECTION_SKIP_KEYS"),
		SkipPaths:         env.List("XSS_PROTECTION_SKIP_PATHS"),
		SkipRoutes:        env.List("XSS_PROTECTION_SKIP_ROUTES"),
		Global:            env.Bool("XSS_PROTECTION_GLOBAL", false),
		UploadPeekBytes:   env.Int("XSS_PROTECTION_UPLOAD_PEEK_BYTES", DefaultUploadPeekBytes),
	}
	for _, change := range p.configure {
		change(&cfg)
	}
	if cfg.UploadPeekBytes <= 0 {
		return fmt.Errorf("%w: XSS_PROTECTION_UPLOAD_PEEK_BYTES must be greater than zero", ErrInvalidConfig)
	}

	protector, err := core.New(
		core.WithProfile(cfg.Profile),
		core.WithEvilTags(cfg.EvilTags...),
		core.WithEvilAttributes(cfg.EvilAttributes...),
		core.WithBladeEchoes(cfg.AllowBladeEchoes),
		core.WithBladeEchoTags(cfg.BladeEchoTags...),
		core.WithCompletelyReplace(cfg.CompletelyReplace),
		core.WithSkipKeys(cfg.SkipKeys...),
	)
	if err != nil {
		return err
	}
	p.state.Store(&state{cfg: cfg, protector: protector})

	app.Services(p)
	if cfg.Global {
		app.Middleware(func(m *laravel.Middleware) {
			m.Web.Append(CleanInput{})
			m.API.Append(CleanInput{})
		})
	}

	return nil
}

// Protector returns the Protector built by Register, or nil before that.
func (p *Package) Protector() *Protector {
	if s := p.state.Load(); s != nil {
		return s.protector
	}

	return nil
}

// Config returns the settings in use, or the zero Config before Register.
func (p *Package) Config() Config {
	if s := p.state.Load(); s != nil {
		return s.cfg
	}

	return Config{}
}

// From returns the Protector of the application that ctx carries. Like
// laravel.ServicesOf it panics when the application did not install the
// package.
func From(ctx context.Context) *Protector {
	return laravel.ServicesOf[*Package](ctx).Protector()
}

// Clean cleans one string with the application's settings. It returns the
// cleaned text and whether the input was malicious.
func Clean(ctx context.Context, s string) (string, bool) {
	return From(ctx).CleanString(s)
}

// CleanMap cleans decoded input, such as JSON, with the application's
// settings and returns a cleaned copy with the keys that were malicious.
func CleanMap(ctx context.Context, input map[string]any) (map[string]any, Result) {
	return From(ctx).CleanMap(input)
}

var errNotRegistered = errors.New("xssprotection: the package is not registered")
