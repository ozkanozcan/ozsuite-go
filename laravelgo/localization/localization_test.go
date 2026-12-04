package localization_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/ozkanozcan/ozsuite-go/laravelgo/localization"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"
	"go.laravel.com/routing"
	"go.laravel.com/web"
)

var translations = localization.MapTranslator{
	"en": {"routes.about": "about", "routes.view": "view/{id}"},
	"es": {"routes.about": "acerca", "routes.view": "ver/{id}"},
}

func setup(t *testing.T, env map[string]string, mw ...web.Middleware) (*laraveltest.Client, *localization.Package) {
	t.Helper()
	pkg := localization.New(func(c *localization.Config) { c.Translations = translations })
	routes := func(route *routing.Router, _ *config.Config) {
		pkg.Routes(route, func(g *localization.Group) {
			g.Get("/", func(r *web.Request) *web.Response {
				h := localization.For(r.Context())
				return web.Text(h.Locale() + " " + h.Direction())
			}).Name("home")
			g.GetT("routes.about", func(r *web.Request) *web.Response {
				u, _ := localization.For(r.Context()).URL("es")
				return web.Text(u)
			})
			g.GetT("routes.view", func(r *web.Request) *web.Response {
				u, err := localization.For(r.Context()).URL("es")
				if err != nil {
					return web.Text(err.Error())
				}
				return web.Text(u)
			})
			g.Get("/selector", func(r *web.Request) *web.Response {
				var b strings.Builder
				for _, a := range localization.For(r.Context()).Alternates() {
					b.WriteString(a.Locale.Code + "=" + a.URL + ";")
				}
				return web.Text(b.String())
			})
		}, mw...)
		route.Get("/skipped", func(*web.Request) *web.Response { return web.Text("skipped") })
	}
	c := laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{pkg},
		Routes:   laravel.Routes{Web: routes},
	}, laraveltest.Env(env)).WithoutRedirects()
	return c, pkg
}

var both = map[string]string{"LOCALIZATION_LOCALES": "en,es"}

func TestLocaleDetectionAndHelpers(t *testing.T) {
	c, pkg := setup(t, both)
	c.Get("/en").AssertOK().AssertSee("en ltr")
	c.Get("/es").AssertOK().AssertSee("es ltr")
	c.Get("/es/acerca").AssertOK().AssertSee("http://example.com/es/acerca")
	c.Get("/en/about").AssertOK().AssertSee("/es/acerca")
	c.Get("/en/view/7").AssertOK().AssertSee("/es/ver/7")
	c.Get("/en/selector").AssertSee("en=")
	c.Get("/en/missing").AssertNotFound()
	if pkg.Localization() == nil || localization.From(c.Context()) != pkg.Localization() {
		t.Error("From must return the service")
	}
}

func TestHiddenDefaultAndRedirectFilter(t *testing.T) {
	env := map[string]string{"LOCALIZATION_LOCALES": "en,es", "LOCALIZATION_HIDE_DEFAULT_LOCALE_IN_URL": "true"}
	c, _ := setup(t, env, localization.RedirectFilter{})
	c.Get("/").AssertOK().AssertSee("en ltr")
	c.Get("/about").AssertOK()
	c.Get("/es/acerca").AssertOK()
	c.Get("/en/about").AssertStatus(302).AssertHeader("Location", "http://example.com/about").AssertHeader("Vary", "Accept-Language")
	c.Get("/en").AssertStatus(302)
	c.Get("/selector").AssertSee("es=http://example.com/es/selector")
}

func TestSessionRedirect(t *testing.T) {
	env := map[string]string{"LOCALIZATION_LOCALES": "en,es", "LOCALIZATION_HIDE_DEFAULT_LOCALE_IN_URL": "true"}
	c, _ := setup(t, env, localization.SessionRedirect{})
	// Visiting a prefixed URL stores the locale; the bare URL then redirects to it.
	c.Get("/es/acerca").AssertOK()
	c.Get("/").AssertStatus(302).AssertHeader("Location", "http://example.com/es")
	// Without a stored locale the Accept-Language header is negotiated.
	n, _ := setup(t, env, localization.SessionRedirect{})
	n.WithHeader("Accept-Language", "es-ES,es;q=0.9").Get("/").AssertStatus(302).AssertHeader("Location", "http://example.com/es")
	m, _ := setup(t, env, localization.SessionRedirect{})
	m.WithHeader("Accept-Language", "en").Get("/").AssertOK()
}

func TestCookieRedirect(t *testing.T) {
	env := map[string]string{"LOCALIZATION_LOCALES": "en,es", "LOCALIZATION_HIDE_DEFAULT_LOCALE_IN_URL": "true"}
	c, _ := setup(t, env, localization.CookieRedirect{})
	c.WithCookie("locale", "es").Get("/").AssertStatus(302).AssertHeader("Location", "http://example.com/es")
	d, _ := setup(t, env, localization.CookieRedirect{})
	res := d.Get("/es/acerca").AssertOK()
	if res.Cookie("locale") == nil {
		t.Error("the locale cookie must be set for a prefixed URL")
	}
	d.Get("/").AssertStatus(302).AssertHeader("Location", "http://example.com/es")
}

func TestIgnoredPathsAndMethods(t *testing.T) {
	env := map[string]string{"LOCALIZATION_LOCALES": "en,es", "LOCALIZATION_HIDE_DEFAULT_LOCALE_IN_URL": "true", "LOCALIZATION_URLS_IGNORED": "/en/about"}
	c, _ := setup(t, env, localization.RedirectFilter{})
	c.Get("/en/about").AssertOK()
	c.Get("/skipped").AssertOK()
}

func TestRegisterErrors(t *testing.T) {
	for name, tt := range map[string]struct {
		env  map[string]string
		want error
	}{
		"unknown locale":  {map[string]string{"LOCALIZATION_LOCALES": "en,xx"}, localization.ErrInvalidConfig},
		"default absent":  {map[string]string{"LOCALIZATION_LOCALES": "en,es", "LOCALIZATION_DEFAULT_LOCALE": "tr"}, localization.ErrUnsupportedLocale},
		"bad mapping":     {map[string]string{"LOCALIZATION_LOCALES": "en,es", "LOCALIZATION_LOCALES_MAPPING": "en"}, localization.ErrInvalidConfig},
		"default unknown": {map[string]string{"LOCALIZATION_DEFAULT_LOCALE": "xx"}, localization.ErrInvalidConfig},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := laravel.New(laravel.Options{Packages: []laravel.Package{localization.New()}, Env: config.NewEnv(tt.env)})
			if !errors.Is(err, tt.want) {
				t.Errorf("err = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestMappingEnvAndCommands(t *testing.T) {
	env := map[string]string{"LOCALIZATION_LOCALES": "en,es", "LOCALIZATION_LOCALES_MAPPING": "es:espanol", "LOCALIZATION_LOCALES_ORDER": "es,en"}
	c, _ := setup(t, env)
	c.Get("/espanol/acerca").AssertOK()
	c.Get("/es/acerca").AssertNotFound()
	c.Command("localization:locales").AssertSuccessful().AssertOutputContains("espanol")
	c.Command("localization:routes es").AssertSuccessful().AssertOutputContains("acerca")
	c.Command("localization:routes de").AssertFailed()
}
