package browserdetect_test

import (
	"testing"
	"testing/fstest"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/ozkanozcan/ozsuite-go/laravelgo/browserdetect"
)

const (
	iphone  = "Mozilla/5.0 (iPhone; CPU iPhone OS 17_2 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.2 Mobile/15E148 Safari/604.1"
	ipad    = "Mozilla/5.0 (iPad; CPU OS 17_2 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.2 Mobile/15E148 Safari/604.1"
	windows = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36"
	ie9     = "Mozilla/5.0 (compatible; MSIE 9.0; Windows NT 6.1; Trident/5.0)"
	webview = "Mozilla/5.0 (Linux; Android 5.1.1; Nexus 5 Build/LMY48B; wv) AppleWebKit/537.36 (KHTML, like Gecko) Version/4.0 Chrome/43.0.2357.65 Mobile Safari/537.36"
	bot     = "Mozilla/5.0 (compatible; Googlebot/2.1; +http://www.google.com/bot.html)"
)

var views = fstest.MapFS{
	"page.html": {Data: []byte(`{{if isMobile}}MOBILE{{else if isTablet}}TABLET{{else}}DESKTOP{{end}}
type={{deviceType}}
name={{(browser).BrowserName}}
platform={{browser "platformName"}}
snake={{browser "is_chrome"}}
bot={{if browser "isBot"}}yes{{else}}no{{end}}
ie9={{if isIEVersion 9}}yes{{else}}no{{end}}
ielt={{if isIEVersion 10 "<"}}yes{{else}}no{{end}}
chrome={{isChrome}} firefox={{isFirefox}} android={{isAndroid}} inapp={{isInApp}}`)},
	"broken.html": {Data: []byte(`{{browser "noSuchKey"}}`)},
}

func routes(route *routing.Router, _ *config.Config) {
	route.Get("/page", func(*web.Request) *web.Response { return web.View("page", nil) })
	route.Get("/broken", func(*web.Request) *web.Response { return web.View("broken", nil) })
	route.Get("/handler", func(r *web.Request) *web.Response {
		d := browserdetect.Detect(r)

		return web.Text(d.DeviceType() + "|" + d.BrowserName + "|" + d.PlatformName)
	})
}

func app(t *testing.T, env map[string]string, configure ...func(*browserdetect.Config)) *laraveltest.Client {
	t.Helper()

	return laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{browserdetect.New(configure...)},
		Views:    views,
		Routes:   laravel.Routes{Web: routes},
	}, laraveltest.Env(env))
}

func TestRegisterDefaults(t *testing.T) {
	client := app(t, nil)

	cfg := browserdetect.From(client.Context()).Config()
	if !cfg.Cache || cfg.CacheInterval.Seconds() != 10080 || cfg.CacheMaxEntries != 10000 || cfg.MaxHeaderLength != 2048 {
		t.Errorf("config = %+v", cfg)
	}
}

func TestRegisterReadsTheEnvironment(t *testing.T) {
	client := app(t, map[string]string{
		"BROWSER_DETECT_CACHE":             "false",
		"BROWSER_DETECT_CACHE_INTERVAL":    "60",
		"BROWSER_DETECT_CACHE_MAX_ENTRIES": "5",
		"BROWSER_DETECT_MAX_HEADER_LENGTH": "10",
	})

	cfg := browserdetect.From(client.Context()).Config()
	if cfg.Cache || cfg.CacheInterval.Seconds() != 60 || cfg.CacheMaxEntries != 5 || cfg.MaxHeaderLength != 10 {
		t.Errorf("config = %+v", cfg)
	}
	if got := browserdetect.From(client.Context()).Parse(windows).UserAgent; got != "Mozilla/5." {
		t.Errorf("user agent = %q", got)
	}
}

func TestConfigureFunctionsOverrideTheEnvironment(t *testing.T) {
	client := app(t, map[string]string{"BROWSER_DETECT_MAX_HEADER_LENGTH": "10"},
		func(c *browserdetect.Config) { c.MaxHeaderLength = 20 })

	if got := browserdetect.From(client.Context()).Config().MaxHeaderLength; got != 20 {
		t.Errorf("max header length = %d", got)
	}
}

func TestPackageAccessors(t *testing.T) {
	pkg := browserdetect.New()
	if pkg.Parser() != nil || pkg.Config() != (browserdetect.Config{}) {
		t.Error("an unregistered package has no parser")
	}

	laraveltest.New(t, laravel.Options{Packages: []laravel.Package{pkg}})
	if pkg.Parser() == nil || !pkg.Config().Cache {
		t.Error("Register builds the parser")
	}

	// Registering again is safe.
	laraveltest.New(t, laravel.Options{Packages: []laravel.Package{pkg}})
}

func TestADetectsTheRequestsUserAgentInAHandler(t *testing.T) {
	client := app(t, nil)

	client.WithHeader("User-Agent", iphone).Get("/handler").AssertOK().AssertSee("Mobile|Mobile Safari 17.2|iOS 17.2")
	client.WithHeader("User-Agent", windows).Get("/handler").AssertOK().AssertSee("Desktop|Chrome 120|Windows 10")
	client.WithHeader("User-Agent", bot).Get("/handler").AssertOK().AssertSee("Bot|")
}

func TestAPhoneSeesTheMobileBranch(t *testing.T) {
	client := app(t, nil)

	client.WithHeader("User-Agent", iphone).Get("/page").AssertOK().
		AssertSee("MOBILE").AssertSee("type=Mobile").AssertSee("name=Mobile Safari 17.2").
		AssertSee("platform=iOS 17.2").AssertSee("bot=no")
}

func TestATabletSeesTheTabletBranch(t *testing.T) {
	app(t, nil).WithHeader("User-Agent", ipad).Get("/page").AssertOK().AssertSee("TABLET").AssertSee("type=Tablet")
}

func TestADesktopSeesTheDesktopBranchAndTheFlags(t *testing.T) {
	app(t, nil).WithHeader("User-Agent", windows).Get("/page").AssertOK().
		AssertSee("DESKTOP").
		AssertSee("snake=true").
		AssertSee("chrome=true firefox=false android=false inapp=false").
		AssertSee("ie9=no")
}

func TestInternetExplorerVersionsCompareInATemplate(t *testing.T) {
	app(t, nil).WithHeader("User-Agent", ie9).Get("/page").AssertOK().AssertSee("ie9=yes").AssertSee("ielt=yes")
}

func TestTheInAppFlagIsAvailable(t *testing.T) {
	app(t, nil).WithHeader("User-Agent", webview).Get("/page").AssertOK().AssertSee("inapp=true").AssertSee("android=true")
}

func TestARequestWithoutAUserAgentIsAnUnknownDesktop(t *testing.T) {
	app(t, nil).WithHeader("User-Agent", "").Get("/handler").AssertOK().AssertSee("Desktop||")
}

func TestAnUnknownKeyFailsTheRender(t *testing.T) {
	app(t, nil).WithHeader("User-Agent", windows).Get("/broken").AssertStatus(500)
}

func TestTheParseCommandPrintsWhatItFound(t *testing.T) {
	app(t, nil).Command(`browser-detect:parse --agent="` + iphone + `"`).AssertSuccessful().
		AssertOutputContains("Mobile Safari 17.2").
		AssertOutputContains("iOS 17.2").
		AssertOutputContains("WebKit")

	app(t, nil).Command("browser-detect:parse").AssertFailed()
}
