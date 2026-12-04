// Package agent is the Laravel Go adapter of github.com/ozkanozcan/ozsuite-go/agent,
// a user agent parser: browser, platform, device, device type, versions, robots
// and accept languages.
//
// It is the Laravel Go counterpart of jenssegers/agent and a community
// package, not an official Laravel package. It plays the part of the PHP
// package's service provider and Agent facade: it registers a package service
// and a middleware that parses each request's User-Agent once, and adds
// template functions.
//
// Install it in bootstrap/app.go:
//
//	Packages: []laravel.Package{agent.New()},
//
// then, in a handler:
//
//	a := agent.Request(r)
//	if a.IsMobile() { ... }
//
// and in a view:
//
//	{{ if isMobile }}...{{ end }}
package agent

import (
	"context"
	"html/template"
	"net/http"

	core "github.com/ozkanozcan/ozsuite-go/agent"
	laravel "go.laravel.com"
	"go.laravel.com/web"
)

// Types and constants of the core module, re-exported so applications import one package.
type (
	// Agent answers questions about one user agent.
	Agent = core.Agent
	// Info is a snapshot of everything an Agent can tell.
	Info = core.Info
	// DeviceType is desktop, phone, tablet, robot or other.
	DeviceType = core.DeviceType
	// Option customizes New of the core module.
	Option = core.Option
)

// Device types.
const (
	// DeviceDesktop is a desktop or laptop.
	DeviceDesktop = core.DeviceDesktop
	// DevicePhone is a mobile phone.
	DevicePhone = core.DevicePhone
	// DeviceTablet is a tablet.
	DeviceTablet = core.DeviceTablet
	// DeviceRobot is a crawler or other automated client.
	DeviceRobot = core.DeviceRobot
	// DeviceOther is anything else.
	DeviceOther = core.DeviceOther
)

var (
	// Parse returns the Agent of a user agent string, like new Agent() plus setUserAgent() in PHP.
	Parse = core.New
	// ParseAcceptLanguage parses an Accept-Language header value.
	ParseAcceptLanguage = core.ParseAcceptLanguage
	// WithHeaders gives an Agent the request headers.
	WithHeaders = core.WithHeaders
	// WithHeader gives an Agent one request header.
	WithHeader = core.WithHeader
)

// Config is the package's settings, read from the environment by Register.
type Config struct {
	// Middleware installs the Middleware on the web and API stacks
	// (AGENT_MIDDLEWARE, default true). Without it, Request still works but
	// parses on each call, and the template functions report an empty agent.
	Middleware bool
}

// Package installs the agent service in a Laravel Go application. Create it with [New].
type Package struct {
	configure []func(*Config)
}

// New returns the package. Each configure function changes the settings that
// Register read from the environment.
func New(configure ...func(*Config)) *Package {
	return &Package{configure: configure}
}

// Register reads the AGENT_* settings, applies the configure functions, adds the
// middleware when enabled and registers the package service and the template
// functions. It is safe to call more than once.
func (p *Package) Register(app *laravel.Registrar) error {
	cfg := Config{Middleware: app.Env().Bool("AGENT_MIDDLEWARE", true)}
	for _, change := range p.configure {
		change(&cfg)
	}

	app.Services(p)
	if cfg.Middleware {
		app.Middleware(func(m *laravel.Middleware) {
			m.Web.Append(Middleware{})
			m.API.Append(Middleware{})
		})
	}
	app.ViewFuncs(viewFuncs)

	return nil
}

// From returns the package service of the application that ctx carries. Like
// laravel.ServicesOf it panics when the application did not install the package.
func From(ctx context.Context) *Package {
	return laravel.ServicesOf[*Package](ctx)
}

// Parse returns the Agent of a user agent string.
func (*Package) Parse(userAgent string, opts ...Option) *Agent { return core.New(userAgent, opts...) }

// Request returns the Agent of a request. It is the Agent facade of the PHP
// package: it reuses the one the Middleware parsed, or parses the request.
func (*Package) Request(r *web.Request) *Agent { return Request(r) }

type ctxKey struct{}

// Middleware parses the request's User-Agent and headers once and keeps the
// Agent in the request context, for [Request], [FromContext] and the template
// functions. Register adds it to the web and API stacks unless AGENT_MIDDLEWARE
// is false; add it to a route group yourself in that case.
type Middleware struct{}

// Handle implements web.Middleware.
func (Middleware) Handle(r *web.Request, next web.Next) *web.Response {
	return next(r.WithContext(context.WithValue(r.Context(), ctxKey{}, core.FromRequest(r.Request))))
}

// Request returns the Agent of a request: the one the Middleware stored, else a
// new one parsed from the request.
func Request(r *web.Request) *Agent {
	if a := FromContext(r.Context()); a != nil {
		return a
	}

	return core.FromRequest(r.Request)
}

// FromHTTP returns the Agent of a plain *http.Request.
func FromHTTP(r *http.Request) *Agent { return core.FromRequest(r) }

// FromContext returns the Agent the Middleware stored in ctx, or nil.
func FromContext(ctx context.Context) *Agent {
	a, _ := ctx.Value(ctxKey{}).(*Agent)

	return a
}

// viewFuncs are the template functions. They read the Agent the Middleware
// stored in the render context, and answer for an empty user agent without it.
func viewFuncs(ctx context.Context) template.FuncMap {
	current := func() *Agent {
		if a := FromContext(ctx); a != nil {
			return a
		}

		return core.New("")
	}

	return template.FuncMap{
		"agent":      current,
		"isMobile":   func() bool { return current().IsMobile() },
		"isTablet":   func() bool { return current().IsTablet() },
		"isPhone":    func() bool { return current().IsPhone() },
		"isDesktop":  func() bool { return current().IsDesktop() },
		"isRobot":    func() bool { return current().IsRobot() },
		"deviceType": func() string { return string(current().DeviceType()) },
		"browser":    func() string { return current().Browser() },
		"platform":   func() string { return current().Platform() },
		"agentIs":    func(name string) bool { return current().Is(name) },
	}
}
