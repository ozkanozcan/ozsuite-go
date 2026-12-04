package agent_test

import (
	"net/http"
	"strings"
	"testing"
	"testing/fstest"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/ozkanozcan/ozsuite-go/laravelgo/agent"
)

const (
	iphone  = `Mozilla/5.0 (iPhone; CPU iPhone OS 6_0 like Mac OS X) AppleWebKit/536.26 (KHTML, like Gecko) Version/6.0 Mobile/10A5376e Safari/8536.25`
	ipad    = `Mozilla/5.0 (iPad; CPU OS 6_0 like Mac OS X) AppleWebKit/536.26 (KHTML, like Gecko) Version/6.0 Mobile/10A5355d Safari/8536.25`
	firefox = `Mozilla/5.0 (Windows NT 6.1; Win64; x64; rv:25.0) Gecko/20100101 Firefox/25.0`
	google  = `Mozilla/5.0 (compatible; Googlebot/2.1; +http://www.google.com/bot.html)`
)

const probeView = `{{ if isMobile }}mobile{{ else }}not-mobile{{ end }}|{{ deviceType }}|{{ browser }}|{{ platform }}|` +
	`{{ if isRobot }}robot{{ end }}{{ if isDesktop }}desktop{{ end }}{{ if isTablet }}tablet{{ end }}{{ if isPhone }}phone{{ end }}|` +
	`{{ if agentIs "Safari" }}safari{{ end }}|{{ (agent).Version "Safari" }}`

func newApp(t *testing.T, vars map[string]string, configure ...func(*agent.Config)) *laraveltest.Client {
	t.Helper()

	handler := func(r *web.Request) *web.Response {
		a := agent.Request(r)

		return web.Text(strings.Join([]string{string(a.DeviceType()), a.Browser(), a.Platform(), a.Robot()}, "|"))
	}

	return laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{agent.New(configure...)},
		Views:    fstest.MapFS{"probe.html": {Data: []byte(probeView)}},
		Routes: laravel.Routes{
			API: func(route *routing.Router, _ *config.Config) { route.Get("/probe", handler) },
			Web: func(route *routing.Router, _ *config.Config) {
				route.Get("/probe", handler)
				route.Get("/view", func(*web.Request) *web.Response { return web.View("probe", nil) })
			},
		},
	}, laraveltest.Env(vars))
}

func TestRequestParsesTheUserAgent(t *testing.T) {
	client := newApp(t, nil)

	for path, prefix := range map[string]string{"/probe": "", "/api/probe": ""} {
		client.WithHeader("User-Agent", iphone).Get(path).AssertOK().AssertSee(prefix + "phone|Safari|iOS|")
		client.WithHeader("User-Agent", ipad).Get(path).AssertOK().AssertSee("tablet|Safari|iOS|")
		client.WithHeader("User-Agent", firefox).Get(path).AssertOK().AssertSee("desktop|Firefox|Windows|")
		client.WithHeader("User-Agent", google).Get(path).AssertOK().AssertSee("robot|")
		client.WithHeader("User-Agent", google).Get(path).AssertOK().AssertSee("|Googlebot")
	}
}

func TestMiddlewareStoresTheAgentInTheContext(t *testing.T) {
	var fromCtx, parsed *agent.Agent
	client := laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{agent.New()},
		Routes: laravel.Routes{API: func(route *routing.Router, _ *config.Config) {
			route.Get("/ctx", func(r *web.Request) *web.Response {
				fromCtx = agent.FromContext(r.Context())
				parsed = agent.Request(r)

				return web.NoContent()
			})
		}},
	})

	client.WithHeader("User-Agent", iphone).Get("/api/ctx").AssertNoContent()
	if fromCtx == nil || fromCtx != parsed || !fromCtx.IsPhone() {
		t.Errorf("the middleware did not store the agent: %v %v", fromCtx, parsed)
	}
}

func TestMiddlewareCanBeTurnedOff(t *testing.T) {
	for name, apply := range map[string]struct {
		vars      map[string]string
		configure []func(*agent.Config)
	}{
		"env":    {vars: map[string]string{"AGENT_MIDDLEWARE": "false"}},
		"config": {configure: []func(*agent.Config){func(c *agent.Config) { c.Middleware = false }}},
	} {
		t.Run(name, func(t *testing.T) {
			var fromCtx *agent.Agent
			var requested *agent.Agent
			client := laraveltest.New(t, laravel.Options{
				Packages: []laravel.Package{agent.New(apply.configure...)},
				Routes: laravel.Routes{API: func(route *routing.Router, _ *config.Config) {
					route.Get("/ctx", func(r *web.Request) *web.Response {
						fromCtx = agent.FromContext(r.Context())
						requested = agent.Request(r)

						return web.NoContent()
					})
				}},
			}, laraveltest.Env(apply.vars))

			client.WithHeader("User-Agent", iphone).Get("/api/ctx").AssertNoContent()
			if fromCtx != nil {
				t.Error("the middleware should not be installed")
			}
			if requested == nil || !requested.IsPhone() {
				t.Error("Request must still parse the request")
			}
		})
	}
}

func TestLanguagesAndHeadersComeFromTheRequest(t *testing.T) {
	var langs []string
	var mobile bool
	client := laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{agent.New()},
		Routes: laravel.Routes{API: func(route *routing.Router, _ *config.Config) {
			route.Get("/h", func(r *web.Request) *web.Response {
				a := agent.Request(r)
				langs, mobile = a.Languages(), a.IsMobile()

				return web.NoContent()
			})
		}},
	})

	client.WithHeader("User-Agent", firefox).WithHeader("Accept-Language", "nl-NL,nl;q=0.8,en-US;q=0.6,en;q=0.4").
		WithHeader("X-Wap-Profile", "http://x/y.xml").Get("/api/h").AssertNoContent()
	if strings.Join(langs, ",") != "nl-nl,nl,en-us,en" || !mobile {
		t.Errorf("languages = %v, mobile = %v", langs, mobile)
	}
}

func TestViewFunctions(t *testing.T) {
	client := newApp(t, nil)

	client.WithHeader("User-Agent", iphone).Get("/view").AssertOK().AssertSee("mobile|phone|Safari|iOS|phone|safari|6.0")
	client.WithHeader("User-Agent", firefox).Get("/view").AssertOK().AssertSee("not-mobile|desktop|Firefox|Windows|desktop||")
	client.WithHeader("User-Agent", ipad).Get("/view").AssertOK().AssertSee("mobile|tablet|Safari|iOS|tablet|safari|6.0")
}

func TestViewFunctionsWithoutTheMiddlewareSeeAnEmptyAgent(t *testing.T) {
	client := newApp(t, map[string]string{"AGENT_MIDDLEWARE": "false"})

	client.WithHeader("User-Agent", iphone).Get("/view").AssertOK().AssertSee("not-mobile|desktop|||desktop||")
}

func TestPackageService(t *testing.T) {
	client := newApp(t, nil)

	svc := agent.From(client.Context())
	if svc == nil {
		t.Fatal("no service")
	}
	a := svc.Parse(google)
	if !a.IsRobot() || a.Robot() != "Googlebot" {
		t.Errorf("Parse: %+v", a.Parse())
	}
	if b := agent.Parse(iphone, agent.WithHeader("Accept-Language", "tr")); !b.IsPhone() || b.Languages()[0] != "tr" {
		t.Error("re-exported Parse")
	}
}

func TestFromHTTPAndReexports(t *testing.T) {
	r, _ := http.NewRequest(http.MethodGet, "/", nil)
	r.Header.Set("User-Agent", ipad)
	if a := agent.FromHTTP(r); a.DeviceType() != agent.DeviceTablet {
		t.Errorf("DeviceType = %s", a.DeviceType())
	}
	if got := agent.ParseAcceptLanguage("en;q=0.1,de"); got[0] != "de" {
		t.Errorf("ParseAcceptLanguage = %v", got)
	}
	if agent.DeviceDesktop != "desktop" || agent.DevicePhone != "phone" || agent.DeviceRobot != "robot" || agent.DeviceOther != "other" {
		t.Error("device type constants")
	}
}
