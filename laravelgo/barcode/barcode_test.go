package barcode_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"html"
	"image/png"
	"io/fs"
	"net/http"
	"strings"
	"testing"
	"testing/fstest"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"
	"go.laravel.com/routing"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"github.com/ozkanozcan/ozsuite-go/laravelgo/barcode"
)

func app(t *testing.T, vars map[string]string, opts func(*laravel.Options), configure ...func(*barcode.Config)) *laraveltest.Client {
	t.Helper()

	options := laravel.Options{Packages: []laravel.Package{barcode.New(configure...)}}
	if opts != nil {
		opts(&options)
	}

	return laraveltest.New(t, options, laraveltest.Env(vars))
}

func TestRegisterDefaults(t *testing.T) {
	client := app(t, nil, nil)
	svc := barcode.From(client.Context())

	g := svc.Generator()
	if g.BarcodeType() != barcode.Code128 {
		t.Errorf("default type = %q", g.BarcodeType())
	}

	svg, err := g.SVGInline("SKU-1")
	if err != nil {
		t.Fatal(err)
	}
	// 60px bars plus 16px text, black on white, text shown.
	for _, want := range []string{`height="76"`, `fill="#000000"`, `fill="#ffffff"`, ">SKU-1</text>"} {
		if !strings.Contains(svg, want) {
			t.Errorf("default SVG lacks %s:\n%s", want, svg)
		}
	}

	if svc.For(barcode.QR).BarcodeType() != barcode.QR || svc.Generator().BarcodeType() != barcode.Code128 {
		t.Error("For must not change the default generator")
	}
}

func TestRegisterReadsTheEnvironment(t *testing.T) {
	client := app(t, map[string]string{
		"BARCODE_TYPE":       "ean-13",
		"BARCODE_WIDTH":      "3",
		"BARCODE_HEIGHT":     "40",
		"BARCODE_MARGIN":     "5",
		"BARCODE_FOREGROUND": "#111827",
		"BARCODE_BACKGROUND": "#ffffff00",
		"BARCODE_SHOW_TEXT":  "false",
		"BARCODE_EC_LEVEL":   "h",
	}, nil)
	g := barcode.From(client.Context()).Generator()

	if g.BarcodeType() != barcode.EAN13 {
		t.Fatalf("type = %q", g.BarcodeType())
	}

	svg, err := g.SVGInline("400638133393")
	if err != nil {
		t.Fatal(err)
	}
	// 95 modules and 5 modules quiet zone each side, 3px each: 315 x 40.
	for _, want := range []string{`width="315"`, `height="40"`, `fill="#111827"`} {
		if !strings.Contains(svg, want) {
			t.Errorf("SVG lacks %s:\n%s", want, svg)
		}
	}
	if strings.Contains(svg, "<rect") || strings.Contains(svg, "<text") {
		t.Errorf("transparent background and hidden text expected:\n%s", svg)
	}

	// The QR level reaches the generator: H makes a bigger code than the default M.
	data := strings.Repeat("level ", 8)
	high := barcode.From(client.Context()).For(barcode.QR)
	plain := barcode.NewGenerator(barcode.QR)
	h, _ := high.Encode(data)
	m, _ := plain.Encode(data)
	if h.Width() <= m.Width() {
		t.Errorf("level H width %d, M width %d", h.Width(), m.Width())
	}
}

func TestRegisterRejectsBadSettings(t *testing.T) {
	tests := map[string]struct {
		vars map[string]string
		want string
	}{
		"type":       {map[string]string{"BARCODE_TYPE": "CODE49"}, "BARCODE_TYPE"},
		"unknown":    {map[string]string{"BARCODE_TYPE": "nope"}, "BARCODE_TYPE"},
		"width":      {map[string]string{"BARCODE_WIDTH": "wide"}, "BARCODE_WIDTH"},
		"height":     {map[string]string{"BARCODE_HEIGHT": "1.5"}, "BARCODE_HEIGHT"},
		"margin":     {map[string]string{"BARCODE_MARGIN": "x"}, "BARCODE_MARGIN"},
		"foreground": {map[string]string{"BARCODE_FOREGROUND": "red"}, "BARCODE_FOREGROUND"},
		"background": {map[string]string{"BARCODE_BACKGROUND": "#12"}, "BARCODE_BACKGROUND"},
		"text":       {map[string]string{"BARCODE_SHOW_TEXT": "maybe"}, "BARCODE_SHOW_TEXT"},
		"level":      {map[string]string{"BARCODE_EC_LEVEL": "Z"}, "BARCODE_EC_LEVEL"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := laravel.New(laravel.Options{
				Packages: []laravel.Package{barcode.New()},
				Env:      config.NewEnv(tc.vars),
			})
			if !errors.Is(err, barcode.ErrInvalidConfig) || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("error = %v, want ErrInvalidConfig naming %s", err, tc.want)
			}
		})
	}

	// Every problem is reported at once.
	_, err := laravel.New(laravel.Options{
		Packages: []laravel.Package{barcode.New()},
		Env:      config.NewEnv(map[string]string{"BARCODE_TYPE": "nope", "BARCODE_WIDTH": "x"}),
	})
	if err == nil || !strings.Contains(err.Error(), "BARCODE_TYPE") || !strings.Contains(err.Error(), "BARCODE_WIDTH") {
		t.Errorf("error = %v, want both settings named", err)
	}
}

func TestConfigureFunctionsOverrideTheEnvironment(t *testing.T) {
	client := app(t, map[string]string{"BARCODE_TYPE": "C39", "BARCODE_HEIGHT": "40"}, nil,
		func(c *barcode.Config) { c.Type = barcode.EAN8; c.ModuleWidth = 1 },
		func(c *barcode.Config) { c.Height = 20 },
	)
	g := barcode.From(client.Context()).Generator()

	if g.BarcodeType() != barcode.EAN8 {
		t.Errorf("type = %q", g.BarcodeType())
	}
	if svg, _ := g.SVGInline("9638507"); !strings.Contains(svg, `height="36"`) || !strings.Contains(svg, `width="87"`) {
		t.Errorf("1px modules, 20px bars + text: %s", svg)
	}
}

func TestRegisterFailsForABadConfiguredType(t *testing.T) {
	for _, change := range []func(*barcode.Config){
		func(c *barcode.Config) { c.Type = "NOPE" },
		func(c *barcode.Config) { c.ErrorCorrection = "Z" },
	} {
		_, err := laravel.New(laravel.Options{
			Packages: []laravel.Package{barcode.New(change)},
			Env:      config.NewEnv(nil),
		})
		if !errors.Is(err, barcode.ErrInvalidConfig) {
			t.Errorf("error = %v, want ErrInvalidConfig", err)
		}
	}
}

func TestRegisterIsRepeatable(t *testing.T) {
	p := barcode.New()
	app1 := laraveltest.New(t, laravel.Options{Packages: []laravel.Package{p}})
	if p.Service() == nil {
		t.Fatal("Service is nil after Register")
	}
	laraveltest.New(t, laravel.Options{Packages: []laravel.Package{p}})

	if barcode.From(app1.Context()) == nil {
		t.Error("From returned nil")
	}
	if barcode.New().Service() != nil {
		t.Error("Service must be nil before Register")
	}
}

func routes(r *routing.Router, _ *config.Config) {
	r.Get("/barcode/svg/{code}", func(r *web.Request) *web.Response {
		return barcode.SVGResponse(barcode.From(r).For(barcode.EAN13), r.PathValue("code"))
	})
	r.Get("/barcode/png/{code}", func(r *web.Request) *web.Response {
		return barcode.PNGResponse(barcode.From(r).For(barcode.EAN13).ModuleWidth(1), r.PathValue("code"))
	})
	r.Get("/qr/png/{code}", func(r *web.Request) *web.Response {
		return barcode.PNGResponse(barcode.From(r).For(barcode.QR), r.PathValue("code"))
	})
	r.Get("/broken.svg", func(r *web.Request) *web.Response {
		return barcode.SVGResponse(barcode.From(r).For("NOPE"), "1")
	})
	r.Get("/huge.png", func(r *web.Request) *web.Response {
		return barcode.PNGResponse(barcode.From(r).For(barcode.QR).ModuleWidth(5000), "1")
	})
}

func TestResponses(t *testing.T) {
	client := app(t, nil, func(o *laravel.Options) { o.Routes = laravel.Routes{Web: routes} })

	res := client.Get("/barcode/svg/400638133393").AssertOK().AssertHeader("Content-Type", "image/svg+xml")
	if !strings.HasPrefix(res.Body, "<?xml") || !strings.Contains(res.Body, ">4006381333931</text>") {
		t.Errorf("SVG body: %.120s", res.Body)
	}

	res = client.Get("/barcode/png/4006381333931").AssertOK().AssertHeader("Content-Type", "image/png")
	img, err := png.Decode(strings.NewReader(res.Body))
	if err != nil {
		t.Fatalf("the body is not a PNG: %v", err)
	}
	// 95 modules + 2 * 10 quiet modules, 1px each, 60px tall.
	if img.Bounds().Dx() != 115 || img.Bounds().Dy() != 60 {
		t.Errorf("PNG size = %v", img.Bounds())
	}

	client.Get("/qr/png/hello").AssertOK().AssertHeader("Content-Type", "image/png")
}

func TestResponseErrors(t *testing.T) {
	client := app(t, nil, func(o *laravel.Options) { o.Routes = laravel.Routes{Web: routes} })

	// Invalid data: 422, and nothing is drawn.
	res := client.Get("/barcode/svg/4006381333932")
	if res.Status != http.StatusUnprocessableEntity || strings.Contains(res.Body, "<svg") {
		t.Errorf("bad check digit: status %d, body %.80s", res.Status, res.Body)
	}
	json := client.WithHeader("Accept", "application/json").Get("/barcode/svg/4006381333932")
	if json.Status != http.StatusUnprocessableEntity || !strings.Contains(json.Body, "check digit is 2, expected 1") {
		t.Errorf("the reason must reach an API client: status %d, %s", json.Status, json.Body)
	}
	client.Get("/barcode/png/123").AssertStatus(http.StatusUnprocessableEntity)
	client.Get("/huge.png").AssertStatus(http.StatusUnprocessableEntity)

	// A misconfigured type is the application's fault.
	client.Get("/broken.svg").AssertStatus(http.StatusInternalServerError)
}

func TestTemplateFunctions(t *testing.T) {
	views := fstest.MapFS{
		"inline.html":  {Data: []byte(`{{barcode .SKU "type" "C39" "height" 30 "text" false "color" "#ff0000"}}`)},
		"uri.html":     {Data: []byte(`<img src="{{barcodeURI .EAN "type" "EAN13" "width" 1}}" alt="EAN">`)},
		"png.html":     {Data: []byte(`<img src="{{barcodePNG .Link "type" "qr" "level" "H" "width" 2 "margin" 1}}">`)},
		"html.html":    {Data: []byte(`{{barcodeHTML .SKU "type" "C128" "width" 2}}`)},
		"base64.html":  {Data: []byte(`<img src="data:image/png;base64,{{barcodeBase64 .Zip "type" "POSTNET" "height" 30}}">`)},
		"gs1.html":     {Data: []byte(`{{barcode .GS1 "type" "GS1-128"}}`)},
		"default.html": {Data: []byte(`{{barcode "A1"}}`)},
		"number.html":  {Data: []byte(`{{barcode .Number "type" "EAN13"}}`)},
		"bad.html":     {Data: []byte(`{{barcode .SKU "type" "EAN13"}}`)},
		"odd.html":     {Data: []byte(`{{barcode .SKU "type"}}`)},
		"name.html":    {Data: []byte(`{{barcode .SKU 5 "x"}}`)},
		"opt.html":     {Data: []byte(`{{barcode .SKU "nope" 1}}`)},
		"width.html":   {Data: []byte(`{{barcode .SKU "width" "wide"}}`)},
		"text.html":    {Data: []byte(`{{barcode .SKU "text" 3}}`)},
		"nil.html":     {Data: []byte(`{{barcode .Missing}}`)},
	}
	client := app(t, nil, func(o *laravel.Options) {
		o.Views = fs.FS(views)
		o.Routes = laravel.Routes{Web: func(r *routing.Router, _ *config.Config) {
			r.Get("/view/{name}", func(r *web.Request) *web.Response {
				return web.View(r.PathValue("name"), map[string]any{
					"SKU": "SKU-42", "EAN": "400638133393", "Link": "https://example.com", "Number": 400638133393,
					"Zip": "55555", "GS1": "(01)09501101530003(17)140704(10)AB-123",
				})
			})
		}}
	})

	body := client.Get("/view/inline").AssertOK().Body
	if !strings.HasPrefix(body, "<svg ") || strings.Contains(body, "<text") || !strings.Contains(body, `fill="#ff0000"`) || strings.Contains(body, "&lt;") {
		t.Errorf("inline SVG must be markup, unescaped and honour the options: %.200s", body)
	}

	body = client.Get("/view/uri").AssertOK().Body
	// html/template writes the "+" of "svg+xml" as an entity; a browser reads it back.
	src := html.UnescapeString(between(body, `src="`, `"`))
	raw, ok := strings.CutPrefix(src, "data:image/svg+xml;base64,")
	if !ok {
		t.Fatalf("the data URI must survive html/template: %.120s", body)
	}
	if svg, err := base64.StdEncoding.DecodeString(raw); err != nil || !strings.Contains(string(svg), "4006381333931") {
		t.Errorf("the URI must carry the SVG: %v", err)
	}

	body = client.Get("/view/png").AssertOK().Body
	raw, ok = strings.CutPrefix(html.UnescapeString(between(body, `src="`, `"`)), "data:image/png;base64,")
	if !ok {
		t.Fatalf("PNG URI: %.120s", body)
	}
	pngBytes, _ := base64.StdEncoding.DecodeString(raw)
	if img, err := png.Decode(bytes.NewReader(pngBytes)); err != nil || img.Bounds().Dx() == 0 {
		t.Errorf("the URI must carry a PNG: %v", err)
	}

	// barcodeBase64 is the raw base64 of a PNG, without a data: prefix.
	body = client.Get("/view/base64").AssertOK().Body
	if raw, err := base64.StdEncoding.DecodeString(html.UnescapeString(between(body, "base64,", `"`))); err != nil {
		t.Errorf("barcodeBase64 output is not base64: %v", err)
	} else if img, err := png.Decode(bytes.NewReader(raw)); err != nil || img.Bounds().Dy() != 30 {
		t.Errorf("barcodeBase64 must carry the PNG: %v", err)
	}

	if body = client.Get("/view/gs1").AssertOK().Body; !strings.Contains(body, ">(01)09501101530003(17)140704(10)AB-123</text>") {
		t.Errorf("GS1-128 text: %.200s", body)
	}

	body = client.Get("/view/html").AssertOK().Body
	if !strings.HasPrefix(body, `<div style="font-size:0;position:relative;`) {
		t.Errorf("HTML bars: %.120s", body)
	}

	if body = client.Get("/view/default").AssertOK().Body; !strings.Contains(body, ">A1</text>") {
		t.Errorf("defaults apply without options: %.200s", body)
	}
	// A number works as data: fmt.Sprint.
	if body = client.Get("/view/number").AssertOK().Body; !strings.Contains(body, ">4006381333931</text>") {
		t.Errorf("number data: %.200s", body)
	}

	for _, name := range []string{"bad", "odd", "name", "opt", "width", "text", "nil"} {
		if res := client.Get("/view/" + name); res.Status != http.StatusInternalServerError {
			t.Errorf("view %s: status %d, want 500", name, res.Status)
		}
	}
}

func between(s, open, closing string) string {
	_, rest, _ := strings.Cut(s, open)
	out, _, _ := strings.Cut(rest, closing)

	return out
}

type product struct {
	EAN string `json:"ean"`
	SKU any    `json:"sku"`
}

func check(t *testing.T, ctx context.Context, p product, typ barcode.Type) validation.Errors {
	t.Helper()

	errs, err := validation.Validate(ctx, &p,
		rule.Field(&p.EAN, barcode.Valid{Type: typ}),
		rule.Field(&p.SKU, barcode.Valid{Type: barcode.Code39}),
	)
	if err != nil {
		t.Fatal(err)
	}

	return errs
}

func TestValidRule(t *testing.T) {
	ctx := context.Background()

	for name, p := range map[string]product{
		"with check digit":    {EAN: "4006381333931"},
		"without check digit": {EAN: "400638133393"},
		"empty":               {},
		"code39 number":       {SKU: float64(1042)},
		"code39 text":         {SKU: "ab-12"},
	} {
		if errs := check(t, ctx, p, barcode.EAN13); len(errs) != 0 {
			t.Errorf("%s: unexpected errors %v", name, errs)
		}
	}

	errs := check(t, ctx, product{EAN: "4006381333932", SKU: "no_underscore"}, barcode.EAN13)
	if len(errs.Messages("ean")) != 1 || !strings.Contains(errs.Messages("ean")[0], "check digit is 2, expected 1") {
		t.Errorf("ean errors = %v", errs)
	}
	if m := errs.Messages("sku"); len(m) != 1 || !strings.Contains(m[0], "C39 barcode data") || !strings.Contains(m[0], "'_'") {
		t.Errorf("sku errors = %v", m)
	}
	if m := check(t, ctx, product{EAN: "12"}, barcode.EAN13).Messages("ean"); len(m) != 1 {
		t.Errorf("a short EAN must fail: %v", m)
	}
}

func TestValidRuleWithABadType(t *testing.T) {
	p := product{EAN: "1"}
	_, err := validation.Validate(context.Background(), &p, rule.Field(&p.EAN, barcode.Valid{Type: "NOPE"}))
	if !errors.Is(err, barcode.ErrUnsupportedType) {
		t.Errorf("error = %v, want ErrUnsupportedType", err)
	}
}

func TestValidRuleWithoutDetailsFromTheLibrary(t *testing.T) {
	p := product{EAN: strings.Repeat("x", 100000)}
	errs, err := validation.Validate(context.Background(), &p, rule.Field(&p.EAN, barcode.Valid{Type: barcode.QR}))
	if err != nil {
		t.Fatal(err)
	}
	m := errs.Messages("ean")
	if len(m) != 1 || strings.Contains(m[0], "xxx") || !strings.Contains(m[0], "QRCODE barcode data") {
		t.Errorf("messages = %v", m)
	}
}

func TestReexports(t *testing.T) {
	if typ, err := barcode.ParseType("upc-a"); err != nil || typ != barcode.UPCA {
		t.Errorf("ParseType = %q, %v", typ, err)
	}
	if _, err := barcode.ParseType("CODE49"); !errors.Is(err, barcode.ErrUnsupportedType) {
		t.Errorf("ParseType(CODE49) = %v", err)
	}
	if c, err := barcode.ParseColor("#fff"); err != nil || c != barcode.RGB(255, 255, 255) {
		t.Errorf("ParseColor = %v, %v", c, err)
	}
	if _, err := barcode.ParseColor("x"); !errors.Is(err, barcode.ErrInvalidColor) {
		t.Error("ParseColor must wrap ErrInvalidColor")
	}
	if l, err := barcode.ParseECLevel("q"); err != nil || l != barcode.LevelQ {
		t.Errorf("ParseECLevel = %q, %v", l, err)
	}
	if len(barcode.Types()) != 36 {
		t.Errorf("Types = %d", len(barcode.Types()))
	}

	err := barcode.Validate(barcode.EAN13, "4006381333932")
	var de *barcode.DataError
	if !errors.Is(err, barcode.ErrChecksum) || !errors.Is(err, barcode.ErrInvalidData) || !errors.As(err, &de) {
		t.Errorf("Validate = %v", err)
	}
	if err := barcode.Validate(barcode.Code128, "a\u00e9"); !errors.Is(err, barcode.ErrInvalidCharacter) {
		t.Errorf("Validate = %v", err)
	}
	if err := barcode.Validate(barcode.Code128, ""); !errors.Is(err, barcode.ErrInvalidLength) {
		t.Errorf("Validate = %v", err)
	}
	if _, err := barcode.NewGenerator(barcode.QR).Height(1).QuietZone(1 << 40).SVG("x"); !errors.Is(err, barcode.ErrImageTooLarge) {
		t.Errorf("SVG = %v", err)
	}
	if _, err := barcode.NewGenerator(barcode.QR).ErrorCorrection("Z").SVG("x"); !errors.Is(err, barcode.ErrInvalidOption) {
		t.Errorf("SVG = %v", err)
	}
}

func TestEveryTypeWorksThroughTheAdapter(t *testing.T) {
	samples := map[barcode.Type]string{
		barcode.EAN2: "05", barcode.EAN5: "52495", barcode.UPCE: "0425261", barcode.MSI: "1234567",
		barcode.MSIChecksum: "1234567", barcode.Code11: "123-45", barcode.Pharmacode: "1234",
		barcode.Pharmacode2Track: "12345", barcode.GS1128: "(10)ABC(21)123456", barcode.Postnet: "55555",
		barcode.Planet: "12345678901", barcode.RMS4CC: "BX11LT1A", barcode.KIX: "1231FZ13XHS",
		barcode.IMB: "01234567094987654321-01234567891",
	}

	for typ, data := range samples {
		client := app(t, map[string]string{"BARCODE_TYPE": string(typ)}, nil)
		g := barcode.From(client.Context()).Generator()
		if g.BarcodeType() != typ {
			t.Errorf("BARCODE_TYPE=%s gives %q", typ, g.BarcodeType())
		}
		if _, err := g.SVG(data); err != nil {
			t.Errorf("%s: %v", typ, err)
		}
		if err := barcode.Validate(typ, data); err != nil {
			t.Errorf("Validate %s: %v", typ, err)
		}
	}

	p := product{EAN: "12345"}
	errs, err := validation.Validate(context.Background(), &p, rule.Field(&p.EAN, barcode.Valid{Type: barcode.Postnet}))
	if err != nil || len(errs.Messages("ean")) != 0 {
		t.Errorf("a valid POSTNET value must pass: %v %v", err, errs)
	}
	p = product{EAN: "12a45"}
	errs, err = validation.Validate(context.Background(), &p, rule.Field(&p.EAN, barcode.Valid{Type: barcode.Postnet}))
	if err != nil || len(errs.Messages("ean")) != 1 {
		t.Errorf("an invalid POSTNET value must fail: %v %v", err, errs)
	}
}
