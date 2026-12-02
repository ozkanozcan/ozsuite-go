package breadcrumbs_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"testing/fstest"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/inertia"
	"go.laravel.com/laraveltest"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/ozkanozcan/ozsuite-go/laravelgo/breadcrumbs"
)

func define(reg *breadcrumbs.Registry) error {
	steps := []struct {
		name string
		def  breadcrumbs.Definition
	}{
		{"home", func(b *breadcrumbs.Builder, _ breadcrumbs.Params) {
			breadcrumbs.PushRoute(b, "Home", "home")
		}},
		{"posts.index", func(b *breadcrumbs.Builder, _ breadcrumbs.Params) {
			b.Parent("home")
			breadcrumbs.PushRoute(b, "Blog", "posts.index")
		}},
		{"post", func(b *breadcrumbs.Builder, p breadcrumbs.Params) {
			id, _ := p.String("post")
			b.Parent("posts.index")
			b.PushTitle("Post " + id)
		}},
		{"broken", func(b *breadcrumbs.Builder, _ breadcrumbs.Params) {
			breadcrumbs.PushRoute(b, "Nowhere", "no.such.route")
		}},
		{"xss", func(b *breadcrumbs.Builder, _ breadcrumbs.Params) {
			b.Parent("home")
			b.PushTitle("<script>alert(1)</script>")
		}},
	}

	for _, s := range steps {
		if err := reg.Define(s.name, s.def); err != nil {
			return err
		}
	}

	// A route whose name differs from its breadcrumb, and one bound by URI.
	reg.Bind("articles.show", "post")
	reg.Bind("inertia.post", "post")
	reg.Bind("trail.show", "post")
	reg.Bind("/legacy/{post}", "post")

	return nil
}

func page(r *web.Request) *web.Response { return web.View("page", nil) }

func routes(route *routing.Router, _ *config.Config) {
	route.Get("/", page).Name("home")
	route.Get("/posts", page).Name("posts.index")
	route.Get("/posts/{post}", page).Name("post")
	route.Get("/articles/{post:slug}", page).Name("articles.show")
	route.Get("/legacy/{post}", page)
	route.Get("/about", page).Name("about")
	route.Get("/anonymous", page)
	route.Get("/broken", page).Name("broken")
	route.Get("/xss", page).Name("xss")
	route.Get("/trail/{post}", func(r *web.Request) *web.Response {
		trail, err := breadcrumbs.From(r).Current(r)
		if err != nil {
			return web.Fail(err)
		}

		return web.JSON(trail)
	}).Name("trail.show")
	route.Get("/inertia/{post}", func(*web.Request) *web.Response { return inertia.Render("Posts/Show") }).Name("inertia.post")
}

var views = fstest.MapFS{
	"page.html": {Data: []byte(`<head>{{breadcrumbsJsonLd}}</head><main>{{breadcrumbs}}</main>`)},
	"app.html":  {Data: []byte(`<div id="app">{{.Body}}</div>`)},
}

func options(define func(*breadcrumbs.Registry) error, configure ...func(*breadcrumbs.Config)) laravel.Options {
	return laravel.Options{
		Packages: []laravel.Package{breadcrumbs.New(define, configure...)},
		Views:    views,
		Routes:   laravel.Routes{Web: routes},
		Middleware: func(m *laravel.Middleware, _ *config.Config) {
			m.Web.Append(inertia.Middleware{
				Share:   breadcrumbs.Share,
				Version: func(*web.Request) string { return "1" },
			})
		},
	}
}

func app(t *testing.T, env map[string]string, configure ...func(*breadcrumbs.Config)) *laraveltest.Client {
	t.Helper()

	return laraveltest.New(t, options(define, configure...), laraveltest.Env(env))
}

func TestRegisterDefaults(t *testing.T) {
	client := app(t, nil)

	cfg := breadcrumbs.From(client.Context()).Config()
	want := breadcrumbs.Config{Style: "bootstrap5", AriaLabel: "breadcrumb"}
	if cfg != want {
		t.Errorf("config = %+v, want %+v", cfg, want)
	}
	if names := breadcrumbs.From(client.Context()).Registry().Names(); len(names) != 5 {
		t.Errorf("names = %v", names)
	}
}

func TestRegisterReadsTheEnvironment(t *testing.T) {
	client := app(t, map[string]string{
		"BREADCRUMBS_STYLE":        "Tailwind",
		"BREADCRUMBS_LINK_CURRENT": "true",
		"BREADCRUMBS_ARIA_LABEL":   "You are here",
		"BREADCRUMBS_STRICT":       "true",
	})

	cfg := breadcrumbs.From(client.Context()).Config()
	want := breadcrumbs.Config{Style: "Tailwind", LinkCurrent: true, AriaLabel: "You are here", Strict: true}
	if cfg != want {
		t.Errorf("config = %+v, want %+v", cfg, want)
	}

	client.Get("/posts/7").AssertOK().
		AssertSee(`aria-label="You are here"`).
		AssertSee(`<li class="inline-flex items-center">`).
		AssertSee(`aria-current="page"`)
}

func TestConfigureFunctionsOverrideTheEnvironment(t *testing.T) {
	client := app(t, map[string]string{"BREADCRUMBS_STYLE": "tailwind"},
		func(c *breadcrumbs.Config) { c.Style = "bootstrap5" },
		func(c *breadcrumbs.Config) { c.LinkCurrent = true },
	)

	client.Get("/posts").AssertOK().
		AssertSee(`<ol class="breadcrumb">`).
		AssertSee(`<a href="http://example.com/posts">Blog</a>`)
}

func TestRegisterFailures(t *testing.T) {
	boom := errors.New("boom")

	tests := map[string]struct {
		define func(*breadcrumbs.Registry) error
		env    map[string]string
		want   error
		text   string
	}{
		"unknown style":      {define: define, env: map[string]string{"BREADCRUMBS_STYLE": "foundation"}, want: breadcrumbs.ErrUnknownStyle, text: "BREADCRUMBS_STYLE"},
		"define fails":       {define: func(*breadcrumbs.Registry) error { return boom }, want: boom},
		"invalid breadcrumb": {define: func(r *breadcrumbs.Registry) error { return r.Define("", nil) }, want: breadcrumbs.ErrInvalidDefinition},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := laravel.New(laravel.Options{
				Packages: []laravel.Package{breadcrumbs.New(tt.define)},
				Env:      config.NewEnv(tt.env),
			})
			if !errors.Is(err, tt.want) {
				t.Fatalf("error = %v, want %v", err, tt.want)
			}
			if !strings.Contains(fmt.Sprint(err), tt.text) {
				t.Errorf("error %q does not mention %q", err, tt.text)
			}
		})
	}
}

func TestRegisterWithoutDefinitionsIsAnEmptyRegistry(t *testing.T) {
	client := laraveltest.New(t, laravel.Options{Packages: []laravel.Package{breadcrumbs.New(nil)}})

	if names := breadcrumbs.From(client.Context()).Registry().Names(); len(names) != 0 {
		t.Errorf("names = %v", names)
	}
}

func TestRegisterIsRepeatable(t *testing.T) {
	pkg := breadcrumbs.New(define)

	for range 2 {
		laraveltest.New(t, laravel.Options{Packages: []laravel.Package{pkg}})
		if pkg.Manager() == nil || len(pkg.Manager().Registry().Names()) != 5 {
			t.Fatalf("manager after Register = %v", pkg.Manager())
		}
	}
}

func TestManagerIsNilBeforeRegister(t *testing.T) {
	if breadcrumbs.New(define).Manager() != nil {
		t.Error("Manager should be nil before Register")
	}
}

func TestTheTrailComesFromTheNamedRoute(t *testing.T) {
	client := app(t, nil)

	res := client.Get("/posts/7").AssertOK()
	res.AssertSee(`<a href="http://example.com">Home</a>`)
	res.AssertSee(`<a href="http://example.com/posts">Blog</a>`)
	res.AssertSee(`<li class="breadcrumb-item active" aria-current="page">Post 7</li>`)
}

func TestARouteNamedDifferentlyIsBoundByName(t *testing.T) {
	client := app(t, nil)

	client.Get("/articles/hello-world").AssertOK().AssertSee(`aria-current="page">Post hello-world</li>`)
}

func TestARouteWithoutANameIsBoundByItsURIPattern(t *testing.T) {
	client := app(t, nil)

	client.Get("/legacy/12").AssertOK().AssertSee(`aria-current="page">Post 12</li>`)
}

func TestAHandlerCanReadTheTrailForAJSONAPI(t *testing.T) {
	client := app(t, nil)

	client.Get("/trail/9").AssertOK().AssertExactJSON([]map[string]any{
		{"title": "Home", "url": "http://example.com"},
		{"title": "Blog", "url": "http://example.com/posts"},
		{"title": "Post 9"},
	})
}

func TestARouteWithoutABreadcrumbRendersNothing(t *testing.T) {
	client := app(t, nil)

	for _, path := range []string{"/about", "/anonymous"} {
		res := client.Get(path).AssertOK().AssertDontSee("<nav").AssertDontSee("ld+json")
		if res.Body != "<head></head><main></main>" {
			t.Errorf("%s body = %q", path, res.Body)
		}
	}
}

func TestStrictModeFailsForARouteWithoutABreadcrumb(t *testing.T) {
	client := app(t, map[string]string{"BREADCRUMBS_STRICT": "true"})

	client.Get("/about").AssertStatus(500).AssertError(breadcrumbs.ErrUnbound)
	client.Get("/anonymous").AssertStatus(500).AssertError(breadcrumbs.ErrUnbound)
	client.Get("/posts/1").AssertOK()
}

func TestAFailedURLFailsTheRender(t *testing.T) {
	client := app(t, nil)

	client.Get("/broken").AssertStatus(500).AssertError(breadcrumbs.ErrDefinition)
}

func TestTitlesAreEscapedInHTML(t *testing.T) {
	client := app(t, nil)

	res := client.Get("/xss").AssertOK().AssertSee(`&lt;script&gt;alert(1)&lt;/script&gt;`)
	if strings.Contains(res.Body, "<script>alert") || !strings.Contains(res.Body, `\u003c/script`) {
		t.Errorf("title not escaped in HTML and JSON-LD: %s", res.Body)
	}
}

func TestJSONLDHasAbsoluteURLsFromTheRequest(t *testing.T) {
	client := app(t, nil)

	res := client.Get("/posts/7").AssertOK()
	res.AssertSee(`<script type="application/ld+json">{"@context":"https://schema.org","@type":"BreadcrumbList"`)
	res.AssertSee(`"item":"http://example.com/posts"`)
	res.AssertSee(`{"@type":"ListItem","position":3,"name":"Post 7"}`)
}

func TestTemplateFunctionsOverrideTheConfiguration(t *testing.T) {
	v := fstest.MapFS{
		"page.html": {Data: []byte(
			`{{breadcrumbsWith "tailwind" true "Here"}}|` +
				`{{range breadcrumbsTrail}}[{{.Title}}]{{end}}|` +
				`{{breadcrumbsWith "" false ""}}`)},
	}
	opts := options(define)
	opts.Views = v
	client := laraveltest.New(t, opts)

	body := client.Get("/posts/7").AssertOK().Body
	parts := strings.Split(body, "|")
	if len(parts) != 3 {
		t.Fatalf("body = %s", body)
	}
	if !strings.Contains(parts[0], `<nav class="flex" aria-label="Here">`) || !strings.Contains(parts[0], `class="text-sm`) {
		t.Errorf("tailwind output = %s", parts[0])
	}
	if parts[1] != "[Home][Blog][Post 7]" {
		t.Errorf("trail = %s", parts[1])
	}
	if !strings.HasPrefix(parts[2], `<nav aria-label="breadcrumb"><ol class="breadcrumb">`) {
		t.Errorf("default output = %s", parts[2])
	}
}

func TestAnUnknownStyleInATemplateFailsTheRender(t *testing.T) {
	opts := options(define)
	opts.Views = fstest.MapFS{"page.html": {Data: []byte(`{{breadcrumbsWith "foundation" false ""}}`)}}
	client := laraveltest.New(t, opts)

	client.Get("/posts/7").AssertStatus(500).AssertError(breadcrumbs.ErrUnknownStyle)
}

func TestTheTrailIsSharedWithInertiaPages(t *testing.T) {
	client := app(t, nil).WithHeader("X-Inertia", "true").WithHeader("X-Inertia-Version", "1")

	res := client.Get("/inertia/7").AssertOK()

	var page struct {
		Component string
		Props     struct {
			Breadcrumbs []breadcrumbs.Crumb `json:"breadcrumbs"`
		}
	}
	if err := json.Unmarshal([]byte(res.Body), &page); err != nil {
		t.Fatalf("body %q: %v", res.Body, err)
	}

	got := page.Props.Breadcrumbs
	if page.Component != "Posts/Show" || len(got) != 3 {
		t.Fatalf("page = %+v", page)
	}
	if got[0].Title != "Home" || got[0].URL != "http://example.com" || got[2].Title != "Post 7" || got[2].URL != "" {
		t.Errorf("crumbs = %+v", got)
	}
}

func TestInertiaGetsAnEmptyArrayWhenThereIsNoTrail(t *testing.T) {
	opts := options(define)
	opts.Routes = laravel.Routes{Web: func(route *routing.Router, _ *config.Config) {
		route.Get("/free", func(*web.Request) *web.Response { return inertia.Render("Free") })
	}}
	client := laraveltest.New(t, opts).WithHeader("X-Inertia", "true").WithHeader("X-Inertia-Version", "1")

	res := client.Get("/free").AssertOK()
	if !strings.Contains(res.Body, `"breadcrumbs":[]`) {
		t.Errorf("body = %s", res.Body)
	}
}

func TestGenerateWorksOutsideARequest(t *testing.T) {
	client := app(t, nil)

	trail, err := breadcrumbs.From(client.Context()).Generate(client.Context(), "post", breadcrumbs.Params{"post": 5})
	if err != nil {
		t.Fatal(err)
	}
	if len(trail) != 3 || trail[0].URL != "http://localhost" {
		t.Errorf("trail = %+v", trail)
	}

	if _, err := breadcrumbs.From(client.Context()).Generate(client.Context(), "nope", nil); !errors.Is(err, breadcrumbs.ErrNotDefined) {
		t.Errorf("error = %v", err)
	}
}

func TestPagesOutsideTheWebGroupHaveNoTrail(t *testing.T) {
	opts := options(define)
	opts.Views = fstest.MapFS{"plain.html": {Data: []byte(`[{{breadcrumbs}}][{{breadcrumbsJsonLd}}][{{len breadcrumbsTrail}}]`)}}
	opts.Routes = laravel.Routes{Bare: func(route *routing.Router, _ *config.Config) {
		route.Get("/bare", func(*web.Request) *web.Response { return web.View("plain", nil) })
	}}
	client := laraveltest.New(t, opts)

	client.Get("/bare").AssertOK().AssertSee("[][][0]")
}
