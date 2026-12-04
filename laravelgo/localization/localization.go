// Package localization adds locale URL prefixes to a Laravel Go application.
//
// It is a thin adapter over the framework-independent core module
// github.com/ozkanozcan/ozsuite-go/localization, the Laravel Go counterpart of
// mcamara/laravel-localization. It reads the LOCALIZATION_* settings, registers
// the core as a service, and offers route registration per locale
// ([Package.Routes]), the middleware [SetLocale], [RedirectFilter],
// [SessionRedirect] and [CookieRedirect], request helpers ([For]), template
// functions and two commands. It is a community package, not an official
// Laravel package.
//
//	pkg := localization.New(func(cfg *localization.Config) {
//		cfg.Translations = localization.MapTranslator{"es": {"routes.about": "acerca-de"}}
//	})
//	// Packages: []laravel.Package{pkg}, and in the routes function:
//	pkg.Routes(route, func(g *localization.Group) {
//		g.Get("/", home).Name("home")
//		g.GetT("routes.about", about)
//	}, localization.RedirectFilter{})
package localization

import (
	"context"
	"fmt"
	"html/template"
	"io/fs"
	"regexp"
	"strings"
	"sync/atomic"

	core "github.com/ozkanozcan/ozsuite-go/localization"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/cookie"
	"go.laravel.com/routing"
	"go.laravel.com/web"
)

// Types and values of the core module, re-exported so applications import one package.
type (
	// Locale describes one supported locale.
	Locale = core.Locale
	// Localization is the core service.
	Localization = core.Localization
	// Context describes a request for URL generation.
	Context = core.Context
	// Alternate is one entry of a language selector.
	Alternate = core.Alternate
	// Translator provides translated route segments.
	Translator = core.Translator
	// MapTranslator is an in-memory Translator.
	MapTranslator = core.MapTranslator
	// AttributeHook translates route attributes per locale.
	AttributeHook = core.AttributeHook
	// LocalizedRoutable is implemented by route values with a key per locale.
	LocalizedRoutable = core.LocalizedRoutable
	// URLOption customizes URL building.
	URLOption = core.URLOption
)

// Errors of the core module, for errors.Is.
var (
	ErrInvalidConfig      = core.ErrInvalidConfig
	ErrNoSupportedLocales = core.ErrNoSupportedLocales
	ErrUnsupportedLocale  = core.ErrUnsupportedLocale
)

// Known returns a locale of the built-in table.
func Known(code string) (Locale, bool) { return core.Known(code) }

// Pick returns built-in locales by code; unknown codes are returned in missing.
func Pick(codes ...string) ([]Locale, []string) { return core.Pick(codes...) }

// WithAttributes gives the route attributes of a URL.
func WithAttributes(attrs map[string]any) URLOption { return core.WithAttributes(attrs) }

// ForceLocale keeps the prefix of a hidden default locale.
func ForceLocale() URLOption { return core.ForceLocale() }

// Config is the package's settings. Register reads the environment, then the
// configure functions change it.
type Config struct {
	core.Config

	// Translations are the translated route segments, locale then key. Used
	// when Translator and TranslationsFS are nil.
	Translations MapTranslator
	// TranslationsFS holds JSON translations laid out as <TranslationsDir>/<locale>/<file>.json
	// (see core LoadJSON). Merged under Translations.
	TranslationsFS fs.FS
	// TranslationsDir is the directory in TranslationsFS. Default "lang".
	TranslationsDir string
	// Translator replaces the above with your own source.
	Translator Translator
	// AttributeHook translates route attributes (the routes.translation event).
	AttributeHook AttributeHook
	// RoutePatterns are route URIs used to recover attributes of URLs that are
	// not the current one. Optional.
	RoutePatterns []string
	// CookieName is the cookie of [CookieRedirect]. Default "locale".
	CookieName string
	// SessionKey is the session key of [SessionRedirect]. Default "locale".
	SessionKey string
}

// Package installs localization in a Laravel Go application. Create it with [New].
type Package struct {
	configure []func(*Config)
	state     atomic.Pointer[installed]
}

type installed struct {
	loc *core.Localization
	cfg Config
}

// New returns the package. Each configure function changes the settings read from the environment.
func New(configure ...func(*Config)) *Package { return &Package{configure: configure} }

// Register reads the LOCALIZATION_* settings, applies the configure
// functions, builds the core service, registers the package as a service,
// the commands and the template functions. It returns an error, which stops
// the application, for invalid settings.
func (p *Package) Register(app *laravel.Registrar) error {
	cfg, err := configFromEnv(app.Env())
	if err != nil {
		return err
	}
	for _, change := range p.configure {
		change(&cfg)
	}
	if len(cfg.Locales) == 0 {
		l, ok := core.Known(cfg.DefaultLocale)
		if !ok {
			return fmt.Errorf("%w: default locale %q is not in the built-in table, set Config.Locales", ErrInvalidConfig, cfg.DefaultLocale)
		}
		cfg.Locales = []Locale{l}
	}

	tr := cfg.Translator
	if tr == nil {
		merged := MapTranslator{}
		if cfg.TranslationsFS != nil {
			dir := cfg.TranslationsDir
			if dir == "" {
				dir = "lang"
			}
			codes := make([]string, len(cfg.Locales))
			for i, l := range cfg.Locales {
				codes[i] = l.Code
			}
			loaded, err := core.LoadJSON(cfg.TranslationsFS, dir, codes)
			if err != nil {
				return err
			}
			merge(merged, loaded)
		}
		merge(merged, cfg.Translations)
		tr = merged
	}
	opts := []core.Option{core.WithTranslator(tr)}
	if cfg.AttributeHook != nil {
		opts = append(opts, core.WithAttributeHook(cfg.AttributeHook))
	}
	loc, err := core.New(cfg.Config, opts...)
	if err != nil {
		return err
	}
	p.state.Store(&installed{loc: loc, cfg: cfg})

	app.Services(p)
	app.Commands(&localesCommand{}, &routesCommand{})
	app.ViewFuncs(viewFuncs)
	return nil
}

func merge(into, from MapTranslator) {
	for locale, m := range from {
		if into[locale] == nil {
			into[locale] = map[string]string{}
		}
		for k, v := range m {
			into[locale][k] = v
		}
	}
}

// Localization returns the core service, or nil before Register.
func (p *Package) Localization() *core.Localization {
	if s := p.state.Load(); s != nil {
		return s.loc
	}
	return nil
}

func (p *Package) settings() Config {
	if s := p.state.Load(); s != nil {
		return s.cfg
	}
	return Config{}
}

// From returns the core service of the application that ctx carries. Like
// laravel.ServicesOf it panics when the package is not installed.
func From(ctx context.Context) *core.Localization {
	return laravel.ServicesOf[*Package](ctx).Localization()
}

func configFromEnv(env *config.Env) (Config, error) {
	def := core.DefaultConfig()
	cfg := Config{Config: def, CookieName: env.String("LOCALIZATION_COOKIE_NAME", "locale"), SessionKey: env.String("LOCALIZATION_SESSION_KEY", "locale")}
	cfg.DefaultLocale = env.String("LOCALIZATION_DEFAULT_LOCALE", env.String("APP_LOCALE", "en"))
	cfg.UseAcceptLanguageHeader = env.Bool("LOCALIZATION_USE_ACCEPT_LANGUAGE_HEADER", def.UseAcceptLanguageHeader)
	cfg.HideDefaultLocaleInURL = env.Bool("LOCALIZATION_HIDE_DEFAULT_LOCALE_IN_URL", false)
	cfg.Order = env.List("LOCALIZATION_LOCALES_ORDER")
	cfg.URLsIgnored = env.List("LOCALIZATION_URLS_IGNORED")
	if m := env.List("LOCALIZATION_HTTP_METHODS_IGNORED"); len(m) > 0 {
		cfg.HTTPMethodsIgnored = m
	}
	if codes := env.List("LOCALIZATION_LOCALES"); len(codes) > 0 {
		locales, missing := core.Pick(codes...)
		if len(missing) > 0 {
			return cfg, fmt.Errorf("%w: LOCALIZATION_LOCALES names %s, which the built-in table does not have", ErrInvalidConfig, strings.Join(missing, ", "))
		}
		cfg.Locales = locales
	}
	for _, pair := range env.List("LOCALIZATION_LOCALES_MAPPING") {
		code, url, ok := strings.Cut(pair, ":")
		if !ok {
			return cfg, fmt.Errorf("%w: LOCALIZATION_LOCALES_MAPPING entry %q must be locale:urlcode", ErrInvalidConfig, pair)
		}
		if cfg.Mapping == nil {
			cfg.Mapping = map[string]string{}
		}
		cfg.Mapping[strings.TrimSpace(code)] = strings.TrimSpace(url)
	}
	return cfg, nil
}

// Group registers the routes of one locale. It embeds the router that is
// prefixed with the locale's URL code (no prefix for a hidden default locale)
// and whose route names start with "<locale>.".
type Group struct {
	*routing.Router
	// Locale is the locale of the routes being registered.
	Locale string
	// Redirecting is true for the extra copy of a hidden default locale that
	// lives under its prefix so that [RedirectFilter] can redirect it.
	Redirecting bool

	pkg *Package
}

// Path registers key as a translated route and returns "/" plus its segment in
// the group's locale, for use as a route URI.
func (g *Group) Path(key string) string {
	return "/" + g.pkg.Localization().Trans(key, g.Locale)
}

// GetT registers a GET route at the translated segment of key and names it
// key, so the middleware knows the current route is a translated one.
func (g *Group) GetT(key string, handler web.Handler) *routing.Route {
	return g.Get(g.Path(key), handler).Name(key)
}

// Routes calls register once per supported locale with a [Group]. The first
// middleware is [SetLocale]; mw follows. A hidden default locale is also
// registered under its prefix so that [RedirectFilter] can send visitors of
// "/en/..." to "/...".
func (p *Package) Routes(route *routing.Router, register func(g *Group), mw ...web.Middleware) {
	loc := p.Localization()
	if loc == nil {
		panic("localization: Routes called before the package was registered")
	}
	chain := append([]web.Middleware{SetLocale{}}, mw...)
	for _, l := range loc.Locales() {
		prefix := loc.Prefix(l.Code)
		r := route
		if prefix != "" {
			r = r.Prefix("/" + prefix)
		}
		register(&Group{Router: r.Name(l.Code + ".").Middleware(chain...), Locale: l.Code, pkg: p})
		if prefix == "" {
			url := loc.URLCode(l.Code)
			register(&Group{Router: route.Prefix("/" + url).Name("redirect." + l.Code + ".").Middleware(chain...), Locale: l.Code, Redirecting: true, pkg: p})
		}
	}
}

type ctxKey struct{}

// request is what the middleware stores in the context of a request.
type request struct {
	ctx    core.Context
	locale string
}

func stateOf(ctx context.Context) *request {
	r, _ := ctx.Value(ctxKey{}).(*request)
	return r
}

var paramName = regexp.MustCompile(`\{(\w+)(?::\w+)?[?*]?\}`)

// build computes the localization state of a request.
func (p *Package) build(r *web.Request) *request {
	loc := p.Localization()
	seg, _, _ := strings.Cut(strings.TrimLeft(r.URL.Path, "/"), "/")
	c := core.Context{
		Root:           r.Root(),
		URL:            r.FullURL(),
		AcceptLanguage: r.Header.Get("Accept-Language"),
		Patterns:       p.settings().RoutePatterns,
	}
	if l, ok := loc.Resolve(seg); ok {
		c.Locale = l
	} else if loc.HideDefault() {
		c.Locale = loc.Default()
	} else {
		c.Locale = loc.Current(c)
	}
	route := r.Route()
	if route.URI != "" {
		attrs := map[string]any{}
		for _, m := range paramName.FindAllStringSubmatch(route.URI, -1) {
			if v := r.PathValue(m[1]); v != "" {
				attrs[m[1]] = v
			}
		}
		c.Attributes = attrs
	}
	if name := route.Name; name != "" {
		for _, prefix := range []string{c.Locale + ".", "redirect." + c.Locale + "."} {
			if key, ok := strings.CutPrefix(name, prefix); ok {
				for _, k := range loc.TranslatedRoutes() {
					if k == key {
						c.RouteKey = key
					}
				}
			}
		}
	}
	return &request{ctx: c, locale: c.Locale}
}

func (p *Package) of(r *web.Request) (*request, *web.Request) {
	if s := stateOf(r.Context()); s != nil {
		return s, r
	}
	s := p.build(r)
	return s, r.WithContext(context.WithValue(r.Context(), ctxKey{}, s))
}

func redirect(target string) *web.Response {
	return web.Redirect(target).WithHeader("Vary", "Accept-Language")
}

// SetLocale is the route middleware that detects the locale from the first URL
// segment (setLocale of the PHP package) and keeps it for the request. Without a
// prefix it uses the default locale when that is hidden, else the negotiated one.
// [Package.Routes] adds it first.
type SetLocale struct{}

// Handle implements web.Middleware.
func (SetLocale) Handle(r *web.Request, next web.Next) *web.Response {
	p := laravel.ServicesOf[*Package](r.Context())
	_, r = p.of(r)
	return next(r)
}

// RedirectFilter redirects "/en/page" to "/page" when the default locale is
// hidden (LaravelLocalizationRedirectFilter), with status 302.
type RedirectFilter struct{}

// Handle implements web.Middleware.
func (RedirectFilter) Handle(r *web.Request, next web.Next) *web.Response {
	p := laravel.ServicesOf[*Package](r.Context())
	s, r := p.of(r)
	if target, ok := p.Localization().FilterRedirect(s.ctx, r.Method, r.URL.Path); ok {
		if r.HasSession() {
			r.Session().Reflash()
		}
		return redirect(target)
	}
	return next(r)
}

// SessionRedirect remembers the locale in the session and redirects to it
// (LocaleSessionRedirect). It needs the StartSession middleware to run first.
type SessionRedirect struct{}

// Handle implements web.Middleware.
func (SessionRedirect) Handle(r *web.Request, next web.Next) *web.Response {
	p := laravel.ServicesOf[*Package](r.Context())
	s, r := p.of(r)
	key := p.settings().SessionKey
	stored, _ := r.Session().Value[string](key)
	d := p.Localization().Remember(s.ctx, r.Method, r.URL.Path, stored)
	if d.Store {
		r.Session().Put(key, d.Locale)
	}
	if d.Redirect != "" {
		r.Session().Reflash()
		return redirect(d.Redirect)
	}
	return next(r)
}

// CookieRedirect remembers the locale in a long-lived cookie and redirects to
// it (LocaleCookieRedirect). The cookie follows the framework's cookie rules
// (encrypted unless excluded from EncryptCookies).
type CookieRedirect struct{}

// Handle implements web.Middleware.
func (CookieRedirect) Handle(r *web.Request, next web.Next) *web.Response {
	p := laravel.ServicesOf[*Package](r.Context())
	s, r := p.of(r)
	name := p.settings().CookieName
	d := p.Localization().Remember(s.ctx, r.Method, r.URL.Path, r.CookieValue(name))
	if d.Redirect != "" {
		return redirect(d.Redirect).WithCookie(cookie.Forever(name, d.Locale))
	}
	res := next(r)
	if d.Store {
		res.WithCookie(cookie.Forever(name, d.Locale))
	}
	return res
}

// Helper gives the localization data of the current request.
type Helper struct {
	loc *core.Localization
	s   *request
	ctx context.Context
}

// For returns the helper of the request that ctx belongs to. Without the
// [SetLocale] middleware it describes the default locale and relative URLs.
func For(ctx context.Context) *Helper {
	p := laravel.ServicesOf[*Package](ctx)
	s := stateOf(ctx)
	if s == nil {
		loc := p.Localization()
		s = &request{ctx: core.Context{Locale: loc.Default()}, locale: loc.Default()}
	}
	return &Helper{loc: p.Localization(), s: s, ctx: ctx}
}

// Locale returns the current locale code.
func (h *Helper) Locale() string { return h.s.locale }

// Info returns the current locale's data (name, native, script, regional, direction).
func (h *Helper) Info() Locale { l, _ := h.loc.Locale(h.s.locale); return l }

// Direction returns "ltr" or "rtl" for the current locale.
func (h *Helper) Direction() string { return h.Info().Direction() }

// Locales returns the supported locales in selector order.
func (h *Helper) Locales() []Locale { return h.loc.Ordered() }

// URL returns the current page in locale.
func (h *Helper) URL(locale string, opts ...URLOption) (string, error) {
	return h.loc.LocalizedURL(h.s.ctx, locale, "", opts...)
}

// LocalizedURL returns rawURL in locale.
func (h *Helper) LocalizedURL(locale, rawURL string, opts ...URLOption) (string, error) {
	return h.loc.LocalizedURL(h.s.ctx, locale, rawURL, opts...)
}

// NonLocalizedURL returns rawURL (the current page when empty) without a locale prefix.
func (h *Helper) NonLocalizedURL(rawURL string) string { return h.loc.NonLocalizedURL(h.s.ctx, rawURL) }

// Alternates returns the current page in every locale: the data of a language
// selector and of hreflang links.
func (h *Helper) Alternates(opts ...URLOption) []Alternate { return h.loc.Alternates(h.s.ctx, opts...) }

// RouteURL returns the URL of the translated route key in locale.
func (h *Helper) RouteURL(locale, key string, attrs map[string]any) (string, bool) {
	return h.loc.RouteURL(h.s.ctx, locale, key, attrs, false)
}

func viewFuncs(ctx context.Context) template.FuncMap {
	return template.FuncMap{
		"locale":    func() string { return For(ctx).Locale() },
		"direction": func() string { return For(ctx).Direction() },
		"locales":   func() []Alternate { return For(ctx).Alternates() },
		"localizedURL": func(locale string) (string, error) {
			return For(ctx).URL(locale)
		},
		"nonLocalizedURL": func() string { return For(ctx).NonLocalizedURL("") },
	}
}

func contextForCommand() core.Context { return core.Context{} }
