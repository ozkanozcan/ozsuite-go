// Package breadcrumbs adds breadcrumbs to Laravel Go applications.
//
// It is a thin adapter over the framework-independent core module
// github.com/ozkanozcan/ozsuite-go/breadcrumbs: it reads the settings from the
// environment, builds a registry from your definitions, registers it as a
// service, resolves the current trail from the matched route, shares it with
// Inertia pages and adds template functions to every view. It is a community
// package, not an official Laravel package, and the counterpart of the PHP
// package diglactic/laravel-breadcrumbs.
//
// Install it in bootstrap/app.go with your definitions:
//
//	Packages: []laravel.Package{breadcrumbs.New(define)},
//
// where define adds the breadcrumbs to a registry. A route's breadcrumb is the
// one with the route's name, or the one bound with [Registry.Bind].
package breadcrumbs

import (
	"context"
	"fmt"
	"html/template"
	"strings"
	"sync/atomic"

	core "github.com/ozkanozcan/ozsuite-go/breadcrumbs"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/inertia"
	"go.laravel.com/urls"
	"go.laravel.com/web"
)

// PropName is the name of the Inertia prop that [Share] adds.
const PropName = "breadcrumbs"

// Types of the core module, re-exported so applications import one package.
type (
	// Registry holds the named breadcrumbs.
	Registry = core.Registry
	// Builder is what a definition receives to add its crumbs.
	Builder = core.Builder
	// Definition adds the crumbs of one breadcrumb.
	Definition = core.Definition
	// Params are the parameters a breadcrumb is generated with.
	Params = core.Params
	// Trail is a generated trail, from the root to the current page.
	Trail = core.Trail
	// Crumb is one step of a trail.
	Crumb = core.Crumb
	// Style is a built-in HTML template.
	Style = core.Style
	// HTMLOptions say how a trail is rendered to HTML.
	HTMLOptions = core.HTMLOptions
	// BreadcrumbList is the schema.org structured data of a trail.
	BreadcrumbList = core.BreadcrumbList
)

// Styles.
const (
	// StyleBootstrap5 renders Bootstrap 5 markup (BREADCRUMBS_STYLE=bootstrap5).
	StyleBootstrap5 = core.StyleBootstrap5
	// StyleTailwind renders Tailwind CSS markup (BREADCRUMBS_STYLE=tailwind).
	StyleTailwind = core.StyleTailwind
)

// Errors of the core module, for errors.Is.
var (
	// ErrNotDefined means no breadcrumb has the requested name.
	ErrNotDefined = core.ErrNotDefined
	// ErrUnbound means the current route has no breadcrumb (strict mode).
	ErrUnbound = core.ErrUnbound
	// ErrTooDeep means breadcrumbs reference each other in a loop.
	ErrTooDeep = core.ErrTooDeep
	// ErrDefinition means a definition failed, for example on a bad URL.
	ErrDefinition = core.ErrDefinition
	// ErrInvalidDefinition means Define got an empty name or a nil function.
	ErrInvalidDefinition = core.ErrInvalidDefinition
	// ErrUnknownStyle means BREADCRUMBS_STYLE is not a known style.
	ErrUnknownStyle = core.ErrUnknownStyle
)

// NewRegistry returns an empty registry, for tests and for code that builds
// a registry without the framework.
func NewRegistry() *Registry { return core.NewRegistry() }

// Config is the package's settings, read from the environment by Register.
type Config struct {
	// Style is the HTML template, "bootstrap5" or "tailwind"
	// (BREADCRUMBS_STYLE).
	Style string
	// LinkCurrent links the last crumb too (BREADCRUMBS_LINK_CURRENT).
	LinkCurrent bool
	// AriaLabel is the aria-label of the nav element (BREADCRUMBS_ARIA_LABEL).
	AriaLabel string
	// Strict makes a route without a breadcrumb an error, [ErrUnbound],
	// instead of an empty trail (BREADCRUMBS_STRICT).
	Strict bool
}

// HTMLOptions returns the rendering options of the configuration. It returns
// an error wrapping [ErrUnknownStyle] when Style is not a known style.
func (c Config) HTMLOptions() (HTMLOptions, error) {
	style, err := core.ParseStyle(c.Style)
	if err != nil {
		return HTMLOptions{}, err
	}

	return HTMLOptions{Style: style, LinkCurrent: c.LinkCurrent, AriaLabel: c.AriaLabel}, nil
}

// Package installs breadcrumbs in a Laravel Go application. Create it with
// [New].
type Package struct {
	define    func(*Registry) error
	configure []func(*Config)
	manager   atomic.Pointer[Manager]
}

// New returns the package. define adds the application's breadcrumbs to the
// registry (it may be nil for an empty registry); each configure function
// changes the settings that Register read from the environment, before the
// registry is built.
func New(define func(*Registry) error, configure ...func(*Config)) *Package {
	return &Package{define: define, configure: configure}
}

// Register reads the BREADCRUMBS_* settings, applies the configure functions,
// builds the registry with the define function and registers the package as a
// service, a web middleware and the view functions breadcrumbs,
// breadcrumbsWith, breadcrumbsJsonLd and breadcrumbsTrail. It returns an
// error, which stops the application from starting, when a setting is invalid
// or define fails. It is safe to call more than once.
func (p *Package) Register(app *laravel.Registrar) error {
	cfg := configFromEnv(app.Env())
	for _, change := range p.configure {
		change(&cfg)
	}

	opts, err := cfg.HTMLOptions()
	if err != nil {
		return fmt.Errorf("%w (check BREADCRUMBS_STYLE in your .env file)", err)
	}

	reg := core.NewRegistry()
	if p.define != nil {
		if err := p.define(reg); err != nil {
			return fmt.Errorf("breadcrumbs: defining breadcrumbs: %w", err)
		}
	}
	p.manager.Store(&Manager{registry: reg, cfg: cfg, opts: opts})

	app.Services(p)
	app.Middleware(func(m *laravel.Middleware) { m.Web.Append(web.MiddlewareFunc(exposeRequest)) })
	app.ViewFuncs(p.viewFuncs)

	return nil
}

// Manager returns the manager built by Register, or nil before that.
func (p *Package) Manager() *Manager { return p.manager.Load() }

// From returns the manager of the application that ctx carries. Like
// laravel.ServicesOf it panics when the application did not install the
// package.
func From(ctx context.Context) *Manager {
	return laravel.ServicesOf[*Package](ctx).Manager()
}

func configFromEnv(env *config.Env) Config {
	return Config{
		Style:       env.String("BREADCRUMBS_STYLE", "bootstrap5"),
		LinkCurrent: env.Bool("BREADCRUMBS_LINK_CURRENT", false),
		AriaLabel:   env.String("BREADCRUMBS_ARIA_LABEL", "breadcrumb"),
		Strict:      env.Bool("BREADCRUMBS_STRICT", false),
	}
}

// Manager holds the registry and settings of an installed package and finds
// the trail of the current request.
type Manager struct {
	registry *Registry
	cfg      Config
	opts     HTMLOptions
}

// Registry returns the registry built by Register. Definitions added after
// startup are seen by later requests.
func (m *Manager) Registry() *Registry { return m.registry }

// Config returns the settings in use.
func (m *Manager) Config() Config { return m.cfg }

// Generate builds the trail of a named breadcrumb. ctx should be a request or
// the context of a job or command, so definitions can generate URLs with it.
func (m *Manager) Generate(ctx context.Context, name string, params Params) (Trail, error) {
	return m.registry.Generate(ctx, name, params)
}

// Current returns the trail of the route that matched r. The breadcrumb is the
// one bound to the route's name with [Registry.Bind], else the one named like
// the route, else the one bound to the route's path pattern, such as
// "/posts/{post}". The route's path parameters are the breadcrumb's Params, as
// strings. A route without a breadcrumb gives an empty, non-nil trail, or an
// error wrapping [ErrUnbound] in strict mode.
func (m *Manager) Current(r *web.Request) (Trail, error) {
	route := r.Route()

	name, ok := m.resolve(route)
	if !ok {
		if m.cfg.Strict {
			return nil, fmt.Errorf("%w: %s", ErrUnbound, describe(route))
		}

		return Trail{}, nil
	}

	return m.registry.Generate(r, name, routeParams(r, route.URI))
}

func (m *Manager) resolve(route web.Route) (string, bool) {
	for _, key := range []string{route.Name, route.URI} {
		if key == "" {
			continue
		}
		if name, ok := m.registry.NameFor(key); ok {
			return name, true
		}
		if key == route.Name && m.registry.Exists(key) {
			return key, true
		}
	}

	return "", false
}

func describe(route web.Route) string {
	switch {
	case route.Name != "":
		return route.Name
	case route.URI != "":
		return route.URI
	default:
		return "unmatched route"
	}
}

// routeParams reads the path parameters named in a route's URI pattern, such
// as {post}, {post:slug}, {year?} or {rest...}, from the request.
func routeParams(r *web.Request, uri string) Params {
	params := Params{}

	for rest := uri; ; {
		start := strings.IndexByte(rest, '{')
		if start < 0 {
			break
		}
		end := strings.IndexByte(rest[start:], '}')
		if end < 0 {
			break
		}

		name := rest[start+1 : start+end]
		rest = rest[start+end+1:]

		name, _, _ = strings.Cut(name, ":")
		name = strings.TrimSuffix(strings.TrimSuffix(name, "?"), "...")
		if name != "" && name != "$" {
			params[name] = r.PathValue(name)
		}
	}

	return params
}

// HTML renders the current trail with the configured style.
func (m *Manager) HTML(r *web.Request) (template.HTML, error) {
	return m.HTMLWith(r, m.opts)
}

// HTMLWith renders the current trail with options of your own.
func (m *Manager) HTMLWith(r *web.Request, opts HTMLOptions) (template.HTML, error) {
	trail, err := m.Current(r)
	if err != nil {
		return "", err
	}

	return trailHTML(trail, opts)
}

// JSONLD renders the current trail as a JSON-LD script element. URLs are made
// absolute with the scheme and host of the request, or with APP_URL outside a
// request. An empty trail renders nothing.
func (m *Manager) JSONLD(r *web.Request) (template.HTML, error) {
	trail, err := m.Current(r)
	if err != nil {
		return "", err
	}

	return trailJSONLD(r, trail), nil
}

// Props returns the Inertia props of the current request: the trail under
// [PropName], as a JSON array of crumbs with title, url and data.
func (m *Manager) Props(r *web.Request) (inertia.Props, error) {
	trail, err := m.Current(r)
	if err != nil {
		return nil, err
	}

	return inertia.Props{PropName: trail}, nil
}

// Share is an inertia.Middleware Share function that adds the current trail as
// the "breadcrumbs" prop. It finds the manager through the request, so it can
// be named in bootstrap/app.go before the application exists:
//
//	m.Web.Append(inertia.Middleware{Share: breadcrumbs.Share})
//
// To share more props, call it from your own function and merge the result.
func Share(r *web.Request) (inertia.Props, error) {
	return From(r).Props(r)
}

// PushRoute adds a crumb that links to a named route of the application, with
// the route's parameters as names and values in pairs, as urls.Route takes
// them. A failed URL fails the definition with [ErrDefinition].
//
//	breadcrumbs.PushRoute(b, "Blog", "blog.index")
//	breadcrumbs.PushRoute(b, post.Title, "posts.show", "post", post.ID)
func PushRoute(b *Builder, title, route string, params ...any) *Builder {
	link, err := urls.Route(b.Context(), route, params...)

	return b.PushURL(title, link, err)
}

func trailHTML(trail Trail, opts HTMLOptions) (template.HTML, error) {
	if err := opts.Validate(); err != nil {
		return "", err
	}

	// The core escapes titles and URLs and only links safe URLs.
	return template.HTML(trail.HTML(opts)), nil //nolint:gosec // escaped by the core renderer
}

func trailJSONLD(ctx context.Context, trail Trail) template.HTML {
	if len(trail) == 0 {
		return ""
	}

	base := strings.TrimRight(urls.To(ctx, "/"), "/")

	// The core escapes <, > and & inside the JSON.
	return template.HTML(trail.JSONLDScript(base)) //nolint:gosec // escaped by the core renderer
}

// requestKey carries the request to the view functions.
type requestKey struct{}

// exposeRequest is the web middleware that lets view functions, which receive
// only a context, find the request they render for.
func exposeRequest(r *web.Request, next web.Next) *web.Response {
	return next(r.WithContext(context.WithValue(r.Context(), requestKey{}, r)))
}

// requestFrom returns the request being rendered, or nil outside the web
// middleware group.
func requestFrom(ctx context.Context) *web.Request {
	r, _ := ctx.Value(requestKey{}).(*web.Request)

	return r
}

// viewFuncs returns the template functions. Laravel also calls it at startup
// with an empty context to learn the names, so the functions read their
// context only when a view calls them.
func (p *Package) viewFuncs(ctx context.Context) template.FuncMap {
	// current is the manager and request of this render, or false for a page
	// outside the web middleware group, which has no trail.
	current := func() (*Manager, *web.Request, bool) {
		m, r := p.Manager(), requestFrom(ctx)

		return m, r, m != nil && r != nil
	}

	return template.FuncMap{
		"breadcrumbs": func() (template.HTML, error) {
			m, r, ok := current()
			if !ok {
				return "", nil
			}

			return m.HTML(r)
		},
		"breadcrumbsWith": func(style string, linkCurrent bool, ariaLabel string) (template.HTML, error) {
			m, r, ok := current()
			if !ok {
				return "", nil
			}

			opts := m.opts
			if style != "" {
				parsed, err := core.ParseStyle(style)
				if err != nil {
					return "", err
				}
				opts.Style = parsed
			}
			opts.LinkCurrent = linkCurrent
			if ariaLabel != "" {
				opts.AriaLabel = ariaLabel
			}

			return m.HTMLWith(r, opts)
		},
		"breadcrumbsJsonLd": func() (template.HTML, error) {
			m, r, ok := current()
			if !ok {
				return "", nil
			}

			return m.JSONLD(r)
		},
		"breadcrumbsTrail": func() (Trail, error) {
			m, r, ok := current()
			if !ok {
				return Trail{}, nil
			}

			return m.Current(r)
		},
	}
}
