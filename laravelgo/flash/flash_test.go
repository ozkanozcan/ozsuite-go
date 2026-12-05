package flash_test

import (
	"errors"
	"net/url"
	"strings"
	"testing"
	"testing/fstest"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/ozkanozcan/ozsuite-go/laravelgo/flash"
)

func store(r *web.Request) *web.Response {
	flash.For(r).Success("Welcome Aboard!")

	return web.Redirect("/page")
}

func several(r *web.Request) *web.Response {
	n := flash.For(r)
	n.Message("Message 1")
	n.Error("Sorry! Please try again.").Important()
	n.Overlay("You are now a member!", "Yay")

	return web.Redirect("/page")
}

// twice flashes through two separate calls of For: they add up.
func twice(r *web.Request) *web.Response {
	flash.For(r).Info("first")
	flash.For(r).Warning("second")

	return web.Redirect("/list")
}

func cleared(r *web.Request) *web.Response {
	flash.For(r).Message("never shown").Clear().Success("only this")

	return web.Redirect("/list")
}

func unsafe(r *web.Request) *web.Response {
	flash.For(r).Message(`<script>alert("x")</script>`)
	flash.For(r).Message(`Read the <a href="/terms">terms</a>.`).AsHTML()

	return web.Redirect("/page")
}

// showNow flashes and renders in the same request.
func showNow(r *web.Request) *web.Response {
	flash.For(r).Info("right now")

	return web.View("page", nil)
}

func list(r *web.Request) *web.Response { return web.JSON(flash.Pending(r)) }

func page(*web.Request) *web.Response { return web.View("page", nil) }

func bootstrap5(*web.Request) *web.Response { return web.View("bootstrap5", nil) }

func twiceInView(*web.Request) *web.Response { return web.View("twice", nil) }

func custom(*web.Request) *web.Response { return web.View("custom", nil) }

func broken(*web.Request) *web.Response { return web.View("broken", nil) }

func apiFlash(r *web.Request) *web.Response {
	flash.For(r).Info("no session here")

	return web.Text("unreachable")
}

func routes(route *routing.Router, _ *config.Config) {
	route.Post("/store", store)
	route.Post("/several", several)
	route.Post("/twice", twice)
	route.Post("/cleared", cleared)
	route.Post("/unsafe", unsafe)
	route.Get("/show-now", showNow)
	route.Get("/list", list)
	route.Get("/page", page)
	route.Get("/bootstrap5", bootstrap5)
	route.Get("/twice-in-view", twiceInView)
	route.Get("/custom", custom)
	route.Get("/broken", broken)
}

var views = fstest.MapFS{
	"page.html":       {Data: []byte(`<main>{{flashMessage}}</main>`)},
	"bootstrap5.html": {Data: []byte(`<main>{{flashMessageWith "bootstrap5"}}</main>`)},
	"broken.html":     {Data: []byte(`{{flashMessageWith "nope"}}`)},
	"twice.html":      {Data: []byte(`<main>{{flashMessage}}|{{flashMessage}}</main>`)},
	"custom.html": {Data: []byte(
		`{{range flashMessages}}<p class="{{.Level}}" data-important="{{.Important}}">{{.Message}}</p>{{end}}` +
			`{{if not flashMessages}}none{{end}}`)},
}

func options(configure ...func(*flash.Config)) laravel.Options {
	return laravel.Options{
		Packages: []laravel.Package{flash.New(configure...)},
		Views:    views,
		Routes: laravel.Routes{
			Web: routes,
			API: func(route *routing.Router, _ *config.Config) { route.Get("/flash", apiFlash) },
		},
	}
}

// app returns a client that does not follow redirects, so a test sees the
// page that comes after the redirect only when it asks for it.
func app(t *testing.T, env map[string]string, configure ...func(*flash.Config)) *laraveltest.Client {
	t.Helper()

	return laraveltest.New(t, options(configure...), laraveltest.Env(env)).WithoutRedirects()
}

func TestMessageFlashedInOneRequestShowsInTheNextAndThenDisappears(t *testing.T) {
	client := app(t, nil)

	client.Post("/store", nil).AssertSessionPresent(flash.SessionKey)

	client.Get("/list").AssertOK().
		AssertSee(`"message":"Welcome Aboard!"`).
		AssertSee(`"level":"success"`)

	client.Get("/list").AssertOK().AssertSee("[]").AssertSessionMissing(flash.SessionKey)
}

func TestMessageIsRenderedOnTheNextPageAndThenGone(t *testing.T) {
	client := app(t, nil)

	client.Post("/store", nil)
	client.Get("/page").AssertOK().
		AssertSeeHTML(`<div class="alert alert-success" role="alert">Welcome Aboard!</div>`)

	client.Get("/page").AssertOK().AssertDontSeeHTML("alert").AssertDontSee("Welcome Aboard!")
}

func TestSeveralMessagesAreChainedInOneRequest(t *testing.T) {
	client := app(t, nil)

	client.Post("/several", nil)
	client.Get("/page").AssertOK().
		AssertSeeInOrder(
			`<div class="alert alert-info" role="alert">Message 1</div>`,
			`<div class="alert alert-danger alert-important" role="alert">`,
			`data-dismiss="alert"`,
			`Sorry! Please try again.`,
			`<div id="flash-overlay-modal" class="modal fade flash-modal">`,
			`<h4 class="modal-title">Yay</h4>`,
			`<p>You are now a member!</p>`,
		)
}

func TestSeparateCallsInOneRequestAddUp(t *testing.T) {
	client := app(t, nil)

	client.Post("/twice", nil)
	client.Get("/list").AssertOK().AssertSeeInOrder(`"message":"first"`, `"message":"second"`)
}

func TestClearDropsTheMessagesFlashedSoFar(t *testing.T) {
	client := app(t, nil)

	client.Post("/cleared", nil)
	client.Get("/list").AssertOK().AssertSee("only this").AssertDontSee("never shown")
}

func TestMessagesAreEscapedUnlessMarkedAsHTML(t *testing.T) {
	client := app(t, nil)

	client.Post("/unsafe", nil)
	client.Get("/page").AssertOK().
		AssertSee("&lt;script&gt;alert(&quot;x&quot;)&lt;/script&gt;").
		AssertDontSeeHTML("<script>").
		AssertSeeHTML(`Read the <a href="/terms">terms</a>.`)
}

func TestRenderingConsumesTheMessagesLikeThePHPView(t *testing.T) {
	client := app(t, nil)

	client.Get("/show-now").AssertOK().AssertSee("right now")
	client.Get("/page").AssertOK().AssertDontSee("right now")
}

func TestSecondCallInTheSamePageHasNothingLeft(t *testing.T) {
	client := app(t, nil)

	client.Post("/store", nil)
	body := client.Get("/twice-in-view").AssertOK().Body

	first, second, _ := strings.Cut(body, "|")
	if !strings.Contains(first, "alert-success") || strings.Contains(second, "alert") {
		t.Errorf("body = %s", body)
	}
}

func TestFlashMessagesFeedsCustomRendering(t *testing.T) {
	client := app(t, nil)

	client.Post("/several", nil)
	body := client.Get("/custom").AssertOK().Body

	for _, want := range []string{
		`<p class="info" data-important="false">Message 1</p>`,
		`<p class="danger" data-important="true">Sorry! Please try again.</p>`,
		`<p class="info" data-important="false">You are now a member!</p>`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("body lacks %q:\n%s", want, body)
		}
	}
	if strings.Contains(body, "none") {
		t.Errorf("reading the list consumed it:\n%s", body)
	}

	client.Get("/custom").AssertOK().AssertSee("none")
}

func TestAPageWithoutMessagesRendersNothing(t *testing.T) {
	app(t, nil).Get("/page").AssertOK().AssertSee("<main></main>")
}

func TestRegisterDefaults(t *testing.T) {
	client := app(t, nil)

	m := flash.From(client.Context())
	want := flash.Config{Style: "bootstrap3", ModalClass: "flash-modal"}
	if m.Config() != want {
		t.Errorf("config = %+v, want %+v", m.Config(), want)
	}
	if m.HTMLOptions() != flash.DefaultHTMLOptions() {
		t.Errorf("options = %+v", m.HTMLOptions())
	}
}

func TestEnvironmentChoosesTheStyle(t *testing.T) {
	client := app(t, map[string]string{"FLASH_STYLE": "Bootstrap5", "FLASH_MODAL_CLASS": "my-modal"})

	client.Post("/several", nil)
	client.Get("/page").AssertOK().
		AssertSeeHTML("alert-dismissible fade show").
		AssertSeeHTML(`class="modal fade my-modal"`).
		AssertSeeHTML(`<h5 class="modal-title">Yay</h5>`).
		AssertDontSeeHTML("data-dismiss")
}

func TestConfigureFunctionsOverrideTheEnvironment(t *testing.T) {
	client := app(t, map[string]string{"FLASH_STYLE": "bootstrap3"},
		func(c *flash.Config) { c.Style = "bootstrap5" })

	client.Post("/store", nil)
	client.Get("/page").AssertOK().AssertSeeHTML(`<div class="alert alert-success" role="alert">Welcome Aboard!</div>`)
	if got := flash.From(client.Context()).Config().Style; got != "bootstrap5" {
		t.Errorf("style = %q", got)
	}
}

func TestStyleArgumentOverridesTheConfiguration(t *testing.T) {
	client := app(t, nil)

	client.Post("/several", nil)
	client.Get("/bootstrap5").AssertOK().AssertSeeHTML(`data-bs-dismiss="alert"`)
}

func TestUnknownStyleArgumentFailsTheRender(t *testing.T) {
	app(t, nil).Get("/broken").AssertStatus(500)
}

func TestRegisterFailsOnAnUnknownStyle(t *testing.T) {
	_, err := laravel.New(laravel.Options{
		Packages: []laravel.Package{flash.New()},
		Env:      config.NewEnv(map[string]string{"FLASH_STYLE": "tailwind"}),
	})

	if !errors.Is(err, flash.ErrUnknownStyle) {
		t.Fatalf("error = %v", err)
	}
	if !strings.Contains(err.Error(), "FLASH_STYLE") {
		t.Errorf("error %q does not mention FLASH_STYLE", err)
	}
}

func TestRegisterIsRepeatable(t *testing.T) {
	pkg := flash.New()

	for range 2 {
		laraveltest.New(t, laravel.Options{Packages: []laravel.Package{pkg}})
		if pkg.Manager() == nil {
			t.Fatal("manager is nil after Register")
		}
	}
}

func TestARouteWithoutASessionIsAServerError(t *testing.T) {
	app(t, nil).Get("/api/flash").AssertStatus(500)
}

func TestSessionStoreKeepsMessagesUnderThePHPKey(t *testing.T) {
	client := app(t, nil)

	client.WithSession(map[string]any{
		flash.SessionKey: []map[string]any{{"message": "seeded", "level": "warning", "important": true}},
	}).Get("/page").AssertOK().
		AssertSeeHTML(`<div class="alert alert-warning alert-important" role="alert">`).
		AssertSee("seeded")
}

func TestPostWithAFormBody(t *testing.T) {
	// The test client passes CSRF protection, so a form post reaches the handler.
	client := app(t, nil)

	client.Post("/store", url.Values{"name": {"Ada"}}).AssertRedirect("/page")
}

func TestNotifierAndRendererWorkWithoutTheFramework(t *testing.T) {
	store := flash.NewMemoryStore()

	flash.NewNotifier(store).Success("Saved").Important()
	store.NextRequest()

	html := flash.Render(store.Pending(), flash.DefaultHTMLOptions())
	if !strings.Contains(html, `class="alert alert-success alert-important"`) {
		t.Errorf("html = %s", html)
	}

	store.NextRequest()
	if len(store.Pending()) != 0 {
		t.Errorf("pending = %+v", store.Pending())
	}
}
