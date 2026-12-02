package qrcode_test

import (
	"bytes"
	"encoding/base64"
	"errors"
	"html"
	"image/png"
	"strings"
	"testing"
	"testing/fstest"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/ozkanozcan/ozsuite-go/laravelgo/qrcode"
)

const viewTemplate = `<div id="inline">{{qrcode .URL}}</div>
<div id="sized">{{qrcode .URL "size" 160 "color" "#1d4ed8" "margin" 1}}</div>
<img id="uri" src="{{qrcodeURI .URL "ec" "H"}}" alt="QR code">
<img id="png" src="{{qrcodeURI .URL "format" "png"}}" alt="QR code">`

type page struct{ URL string }

// newApp boots an application with the package, a view that uses the view
// functions and routes that return the response helpers.
func newApp(t testing.TB, pkg *qrcode.Package, with ...laraveltest.Option) *laraveltest.Client {
	t.Helper()

	return laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{pkg},
		Views: fstest.MapFS{
			"qr.html":      {Data: []byte(viewTemplate)},
			"bad.html":     {Data: []byte(`{{qrcode "x" "size"}}`)},
			"unknown.html": {Data: []byte(`{{qrcode "x" "shape" "round"}}`)},
			"empty.html":   {Data: []byte(`{{qrcode ""}}`)},
			"values.html":  {Data: []byte(`{{qrcode .}}`)},
		},
		Routes: laravel.Routes{Web: func(route *routing.Router, _ *config.Config) {
			route.Get("/page", func(r *web.Request) *web.Response {
				return web.View("qr", page{URL: "https://laravel.com/go"})
			})
			route.Get("/view/{name}", func(r *web.Request) *web.Response {
				return web.View(r.PathValue("name"), qrcode.WiFi{SSID: "Office", Password: "s3cret"})
			})
			route.Get("/svg", func(r *web.Request) *web.Response {
				return qrcode.SVGResponse(qrcode.From(r).Size(240), "https://laravel.com/go")
			})
			route.Get("/png", func(r *web.Request) *web.Response {
				return qrcode.PNGResponse(qrcode.From(r).Size(240), "https://laravel.com/go")
			})
			route.Get("/auto", func(r *web.Request) *web.Response {
				return qrcode.Response(qrcode.From(r).Format(qrcode.FormatPNG), "https://laravel.com/go")
			})
			route.Get("/small", func(r *web.Request) *web.Response {
				return qrcode.PNGResponse(qrcode.From(r).Size(10), "x")
			})
			route.Get("/empty", func(r *web.Request) *web.Response {
				return qrcode.SVGResponse(qrcode.From(r), "")
			})
		}},
	}, with...)
}

func env(vars map[string]string) laraveltest.Option { return laraveltest.Env(vars) }

func TestDefaultsApplyWithoutAnyEnvironment(t *testing.T) {
	client := newApp(t, qrcode.New())

	svg, err := qrcode.From(client.Context()).SVG("x")
	if err != nil {
		t.Fatal(err)
	}

	for _, want := range []string{`width="300"`, `viewBox="0 0 29 29"`, `fill="#ffffff"`, `<path fill="#000000"`} {
		if !strings.Contains(svg, want) {
			t.Errorf("default SVG lacks %q", want)
		}
	}
}

func TestSettingsComeFromTheEnvironment(t *testing.T) {
	client := newApp(t, qrcode.New(), env(map[string]string{
		"QRCODE_SIZE":             "128",
		"QRCODE_MARGIN":           "1",
		"QRCODE_ERROR_CORRECTION": "H",
		"QRCODE_FOREGROUND":       "#112233",
		"QRCODE_BACKGROUND":       "#ffffff00",
		"QRCODE_STYLE":            "dot",
		"QRCODE_ENCODING":         "ISO-8859-1",
	}))

	b := qrcode.From(client.Context())

	svg, err := b.SVG("caf\u00e9")
	if err != nil {
		t.Fatal(err)
	}

	for _, want := range []string{`width="128"`, `fill="#112233"`, "a.5,.5 0 1,0 1,0"} {
		if !strings.Contains(svg, want) {
			t.Errorf("SVG lacks %q:\n%.200s", want, svg)
		}
	}
	if strings.Contains(svg, "<rect") {
		t.Error("a transparent background must not draw a rect")
	}
	if !strings.Contains(svg, `viewBox="0 0 23 23"`) { // 21 modules, margin 1
		t.Errorf("margin 1 should give a 23 module viewBox:\n%.200s", svg)
	}

	if _, err := b.SVG("5 \u20ac"); !errors.Is(err, qrcode.ErrUnsupportedCharacter) {
		t.Errorf("the ISO-8859-1 setting should reject the euro sign, got %v", err)
	}
}

func TestErrorCorrectionSettingChangesTheCode(t *testing.T) {
	low := newApp(t, qrcode.New(), env(map[string]string{"QRCODE_ERROR_CORRECTION": "L"}))
	high := newApp(t, qrcode.New(), env(map[string]string{"QRCODE_ERROR_CORRECTION": "H"}))

	data := strings.Repeat("a", 40)
	a, _ := qrcode.From(low.Context()).Matrix(data)
	b, _ := qrcode.From(high.Context()).Matrix(data)

	if a.Version() >= b.Version() {
		t.Errorf("level H should need a bigger version than L for 40 bytes: L=%d H=%d", a.Version(), b.Version())
	}
}

func TestConfigureFunctionsRunAfterTheEnvironment(t *testing.T) {
	client := newApp(t,
		qrcode.New(func(c *qrcode.Config) { c.Size = 64; c.Foreground = qrcode.RGB(255, 0, 0) }),
		env(map[string]string{"QRCODE_SIZE": "128", "QRCODE_MARGIN": "2"}),
	)

	svg, _ := qrcode.From(client.Context()).SVG("x")

	for _, want := range []string{`width="64"`, `fill="#ff0000"`, `viewBox="0 0 25 25"`} {
		if !strings.Contains(svg, want) {
			t.Errorf("SVG lacks %q", want)
		}
	}
}

func TestInvalidSettingsStopTheApplication(t *testing.T) {
	tests := []struct {
		name string
		vars map[string]string
		want string
	}{
		{"zero size", map[string]string{"QRCODE_SIZE": "0"}, "invalid size"},
		{"huge size", map[string]string{"QRCODE_SIZE": "99999"}, "invalid size"},
		{"negative margin", map[string]string{"QRCODE_MARGIN": "-2"}, "invalid margin"},
		{"size not a number", map[string]string{"QRCODE_SIZE": "big"}, "QRCODE_SIZE"},
		{"bad level", map[string]string{"QRCODE_ERROR_CORRECTION": "X"}, "QRCODE_ERROR_CORRECTION"},
		{"bad foreground", map[string]string{"QRCODE_FOREGROUND": "red"}, "QRCODE_FOREGROUND"},
		{"bad background", map[string]string{"QRCODE_BACKGROUND": "#12"}, "QRCODE_BACKGROUND"},
		{"bad encoding", map[string]string{"QRCODE_ENCODING": "EBCDIC"}, "QRCODE_ENCODING"},
		{"bad style", map[string]string{"QRCODE_STYLE": "round"}, "QRCODE_STYLE"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := laravel.New(laravel.Options{
				Config:   laraveltest.Config(),
				Env:      config.NewEnv(tt.vars),
				Packages: []laravel.Package{qrcode.New()},
			})
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("got %v, want an error mentioning %q", err, tt.want)
			}
		})
	}
}

func TestAConfigureFunctionCanBreakTheSettings(t *testing.T) {
	_, err := laravel.New(laravel.Options{
		Config:   laraveltest.Config(),
		Env:      config.NewEnv(nil),
		Packages: []laravel.Package{qrcode.New(func(c *qrcode.Config) { c.Size = -1 })},
	})
	if !errors.Is(err, qrcode.ErrInvalidSize) {
		t.Fatalf("got %v, want ErrInvalidSize", err)
	}
}

func TestRegisterCanRunMoreThanOnce(t *testing.T) {
	pkg := qrcode.New()

	for i := 0; i < 2; i++ {
		client := newApp(t, pkg)
		if _, err := qrcode.From(client.Context()).SVG("x"); err != nil {
			t.Fatalf("application %d: %v", i, err)
		}
	}

	if _, err := pkg.Builder().SVG("x"); err != nil {
		t.Fatal(err)
	}
}

func TestBuilderBeforeRegisterHasTheLibraryDefaults(t *testing.T) {
	svg, err := qrcode.New().Builder().SVG("x")
	if err != nil || !strings.Contains(svg, `width="300"`) {
		t.Errorf("got %.80s (%v)", svg, err)
	}
}

func TestFromReturnsIndependentBuilders(t *testing.T) {
	client := newApp(t, qrcode.New())

	small := qrcode.From(client.Context()).Size(50)
	again, _ := qrcode.From(client.Context()).SVG("x")
	changed, _ := small.SVG("x")

	if !strings.Contains(again, `width="300"`) || !strings.Contains(changed, `width="50"`) {
		t.Error("changing one builder must not change the defaults")
	}
}

func TestFromPanicsWithoutThePackage(t *testing.T) {
	client := laraveltest.New(t, laravel.Options{})

	defer func() {
		if recover() == nil {
			t.Error("From should panic when the package is not installed")
		}
	}()

	qrcode.From(client.Context())
}

func TestViewFunctionsRenderInlineSVGAndDataURIs(t *testing.T) {
	client := newApp(t, qrcode.New())

	res := client.Get("/page").AssertOK()

	for _, want := range []string{
		`<div id="inline"><svg xmlns="http://www.w3.org/2000/svg"`, // markup, not escaped text
		`width="300"`,
		`<div id="sized"><svg `,
		`width="160" height="160"`,
		`fill="#1d4ed8"`,
		`<img id="uri" src="data:image/svg&#43;xml;base64,`, // html/template writes + as &#43;, which a browser reads back as +
		`<img id="png" src="data:image/png;base64,iVBORw0KGgo`,
	} {
		if !strings.Contains(res.Body, want) {
			t.Errorf("page lacks %q", want)
		}
	}

	for _, bad := range []string{"&lt;svg", "ZgotmplZ", "&#34;"} {
		if strings.Contains(res.Body, bad) {
			t.Errorf("page contains %q", bad)
		}
	}
}

func TestTheRenderedDataURIDecodesToAnSVG(t *testing.T) {
	client := newApp(t, qrcode.New())

	body := client.Get("/page").AssertOK().Body

	_, rest, _ := strings.Cut(body, `<img id="uri" src="`)
	src, _, _ := strings.Cut(rest, `"`)
	src = html.UnescapeString(src)

	encoded, ok := strings.CutPrefix(src, "data:image/svg+xml;base64,")
	if !ok {
		t.Fatalf("unexpected src %.60s", src)
	}

	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil || !strings.HasPrefix(string(raw), "<?xml") || !strings.Contains(string(raw), "<svg ") {
		t.Errorf("the data URI does not hold the SVG: %v", err)
	}
}

func TestViewFunctionsAcceptStringersAndRejectBadOptions(t *testing.T) {
	client := newApp(t, qrcode.New())

	// A value with a String method becomes its text, here the Wi-Fi payload.
	client.Get("/view/values").AssertOK().AssertSee("<svg")

	client.Get("/view/bad").AssertInternalServerError()
	client.Get("/view/unknown").AssertInternalServerError()
	client.Get("/view/empty").AssertInternalServerError()
}

func TestSVGResponse(t *testing.T) {
	client := newApp(t, qrcode.New())

	res := client.Get("/svg").
		AssertOK().
		AssertHeader("Content-Type", "image/svg+xml")

	if !strings.HasPrefix(res.Body, `<?xml version="1.0" encoding="UTF-8"?>`) || !strings.Contains(res.Body, `width="240"`) {
		t.Errorf("unexpected body: %.120s", res.Body)
	}
}

func TestPNGResponse(t *testing.T) {
	client := newApp(t, qrcode.New())

	for _, path := range []string{"/png", "/auto"} {
		res := client.Get(path).AssertOK().AssertHeader("Content-Type", "image/png")

		img, err := png.Decode(bytes.NewReader([]byte(res.Body)))
		if err != nil {
			t.Fatalf("%s: the body is not a PNG: %v", path, err)
		}

		want := 240
		if path == "/auto" {
			want = 300
		}
		if img.Bounds().Dx() != want {
			t.Errorf("%s: width %d, want %d", path, img.Bounds().Dx(), want)
		}
	}
}

func TestResponseFailuresBecomeErrorResponses(t *testing.T) {
	client := newApp(t, qrcode.New())

	client.Get("/small").AssertInternalServerError()
	client.Get("/empty").AssertInternalServerError()
}

func TestConfigBuilderAndDefaults(t *testing.T) {
	def := qrcode.DefaultConfig()
	if def.Size != 300 || def.Margin != 4 || def.ErrorCorrection != qrcode.Medium ||
		def.Foreground != qrcode.Black || def.Background != qrcode.White ||
		def.Encoding != qrcode.EncodingUTF8 || def.Style != qrcode.StyleSquare {
		t.Errorf("DefaultConfig = %+v", def)
	}

	if _, err := def.Builder(); err != nil {
		t.Fatal(err)
	}

	bad := def
	bad.Style = 0
	if _, err := bad.Builder(); !errors.Is(err, qrcode.ErrInvalidOption) {
		t.Errorf("got %v, want ErrInvalidOption", err)
	}
}

func TestReexportedHelpers(t *testing.T) {
	if got := qrcode.Email("a@b.co", "Hi", ""); got != "mailto:a@b.co?subject=Hi" {
		t.Errorf("Email = %q", got)
	}
	if qrcode.Phone("1") != "tel:1" || qrcode.SMS("1", "x") != "sms:1&body=x" || qrcode.Geo(1.5, 2) != "geo:1.5,2" ||
		qrcode.Bitcoin("a", qrcode.BitcoinRequest{Amount: "1"}) != "bitcoin:a?amount=1" {
		t.Error("a payload helper changed")
	}
	if (qrcode.WiFi{SSID: "n", Encryption: qrcode.WiFiOpen}).String() != "WIFI:T:nopass;S:n;;" {
		t.Error("WiFi payload changed")
	}
	if _, err := qrcode.URL("nope"); !errors.Is(err, qrcode.ErrInvalidURL) {
		t.Errorf("URL: got %v", err)
	}
	if c, err := qrcode.ParseColor("#0af"); err != nil || c != qrcode.RGB(0, 170, 255) || c == qrcode.RGBA(0, 170, 255, 1) {
		t.Errorf("ParseColor = %v, %v", c, err)
	}

}
