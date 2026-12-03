package barcode_test

import (
	"encoding/base64"
	"errors"
	"image"
	"image/color"
	"strings"
	"sync"
	"testing"

	"github.com/ozkanozcan/ozsuite-go/barcode"
)

func TestSVG(t *testing.T) {
	svg, err := barcode.New(barcode.EAN13).ModuleWidth(2).Height(80).SVG("400638133393")
	if err != nil {
		t.Fatal(err)
	}

	if !strings.HasPrefix(svg, `<?xml version="1.0" encoding="UTF-8"?>`+"\n<svg ") || !strings.HasSuffix(svg, "</svg>\n") {
		t.Errorf("the document needs the XML prolog and a closing tag:\n%s", svg)
	}

	doc := parseSVG(t, svg)
	// 95 modules * 2px + 2 * 10 modules * 2px quiet zone = 230; 80 + 16 for the text.
	if doc.Width != 230 || doc.Height != 96 || doc.ViewBox != "0 0 230 96" {
		t.Errorf("size = %d x %d, viewBox %q", doc.Width, doc.Height, doc.ViewBox)
	}
	if len(doc.Rect) != 1 || doc.Rect[0].Fill != "#ffffff" || doc.Path.Fill != "#000000" || doc.Path.D == "" {
		t.Errorf("rect %+v, path %+v", doc.Rect, doc.Path)
	}
	if len(doc.Text) != 1 || doc.Text[0] != "4006381333931" {
		t.Errorf("text = %q, want the code with its computed check digit", doc.Text)
	}
	// The first bar of EAN-13 starts after the quiet zone: x = 10 modules * 2px.
	if !strings.HasPrefix(doc.Path.D, "M20,0h2v80h-2z") {
		t.Errorf("path starts %q", doc.Path.D[:20])
	}
}

func TestSVGOptions(t *testing.T) {
	g := barcode.New(barcode.Code128).
		Foreground(barcode.MustColor("#111827")).
		Background(barcode.Transparent()).
		ShowText(false).
		QuietZone(0).
		ModuleWidth(3).
		Height(40)

	svg, err := g.SVGInline("A1")
	if err != nil {
		t.Fatal(err)
	}
	if strings.HasPrefix(svg, "<?xml") || strings.HasSuffix(svg, "\n") {
		t.Errorf("SVGInline must not carry the prolog: %.40s", svg)
	}

	doc := parseSVG(t, svg)
	// start + 2 characters + check + stop = 3*11... width 11*4+13 = 57 modules.
	if doc.Width != 57*3 || doc.Height != 40 {
		t.Errorf("size = %d x %d, want %d x 40", doc.Width, doc.Height, 57*3)
	}
	if len(doc.Rect) != 0 || len(doc.Text) != 0 || doc.Path.Fill != "#111827" {
		t.Errorf("a transparent background has no rect and ShowText(false) no text: %+v %+v", doc.Rect, doc.Text)
	}

	semi, _ := barcode.New(barcode.Code128).Foreground(barcode.MustColor("#00000080")).SVGInline("A")
	if !strings.Contains(semi, `fill="#000000" fill-opacity="0.502"`) {
		t.Errorf("alpha must become fill-opacity: %s", semi)
	}
}

func TestSVGEscapesText(t *testing.T) {
	svg, err := barcode.New(barcode.Code128).SVG(`<a&"b">`)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(svg, "<a&") || !strings.Contains(svg, "&lt;a&amp;&quot;b&quot;&gt;") {
		t.Errorf("text is not escaped:\n%s", svg)
	}
	if doc := parseSVG(t, svg); len(doc.Text) != 1 || doc.Text[0] != `<a&"b">` {
		t.Errorf("text = %q", doc.Text)
	}
}

func TestSVGTwoDimensional(t *testing.T) {
	svg, err := barcode.New(barcode.QR).SVG("hello")
	if err != nil {
		t.Fatal(err)
	}

	doc := parseSVG(t, svg)
	// 21 modules + 2 * 4 quiet modules, 4px each = 116, square.
	if doc.Width != 116 || doc.Height != 116 || len(doc.Text) != 0 {
		t.Errorf("size = %d x %d, text %q", doc.Width, doc.Height, doc.Text)
	}
	// The first dark module is the finder corner at (4, 4) modules = 16px.
	if !strings.HasPrefix(doc.Path.D, "M16,16h28v4h-28z") {
		t.Errorf("path starts %.30q", doc.Path.D)
	}

	// PDF417 rows are 3 modules tall.
	e := mustEncode(t, barcode.New(barcode.PDF417), "stacked")
	pdf, _ := barcode.New(barcode.PDF417).ModuleWidth(2).QuietZone(0).SVG("stacked")
	if doc := parseSVG(t, pdf); doc.Width != e.Width()*2 || doc.Height != e.Height()*6 {
		t.Errorf("PDF417 size = %d x %d, want %d x %d", doc.Width, doc.Height, e.Width()*2, e.Height()*6)
	}

	// 2D types ignore Height.
	same, _ := barcode.New(barcode.QR).Height(500).SVG("hello")
	if same != svg {
		t.Error("Height must not change a 2D code")
	}
}

func TestDataURIs(t *testing.T) {
	g := barcode.New(barcode.EAN8)

	svg, _ := g.SVG("9638507")
	uri, err := g.SVGDataURI("9638507")
	if err != nil {
		t.Fatal(err)
	}
	raw, ok := strings.CutPrefix(uri, "data:image/svg+xml;base64,")
	if !ok {
		t.Fatalf("uri = %.40s", uri)
	}
	if decoded, err := base64.StdEncoding.DecodeString(raw); err != nil || string(decoded) != svg {
		t.Errorf("the URI must carry the SVG: %v", err)
	}

	pngBytes, _ := g.PNG("9638507")
	uri, err = g.PNGDataURI("9638507")
	if err != nil {
		t.Fatal(err)
	}
	raw, ok = strings.CutPrefix(uri, "data:image/png;base64,")
	if !ok {
		t.Fatalf("uri = %.40s", uri)
	}
	if decoded, err := base64.StdEncoding.DecodeString(raw); err != nil || string(decoded) != string(pngBytes) {
		t.Errorf("the URI must carry the PNG: %v", err)
	}

	if _, err := g.SVGDataURI("x"); !errors.Is(err, barcode.ErrInvalidData) {
		t.Errorf("SVGDataURI: %v", err)
	}
	if _, err := g.PNGDataURI("x"); !errors.Is(err, barcode.ErrInvalidData) {
		t.Errorf("PNGDataURI: %v", err)
	}
}

// TestPNGMatchesModules reads every module back from the pixels.
func TestPNGMatchesModules(t *testing.T) {
	fg, bg := color.NRGBA{17, 24, 39, 255}, color.NRGBA{250, 250, 250, 255}

	for typ, data := range samples() {
		if barHeights(typ) {
			continue // covered by TestBarHeightsInPNG
		}
		g := barcode.New(typ).
			ModuleWidth(3).
			Height(20).
			QuietZone(2).
			Foreground(barcode.Color{R: fg.R, G: fg.G, B: fg.B, A: 255}).
			Background(barcode.Color{R: bg.R, G: bg.G, B: bg.B, A: 255})
		e := mustEncode(t, g, data)

		b, err := g.PNG(data)
		if err != nil {
			t.Fatalf("%s: %v", typ, err)
		}
		img := decodePNG(t, b)

		rowH, quietY := 20, 0
		if typ.Is2D() {
			rowH, quietY = 3, 6
			if typ == barcode.PDF417 {
				rowH = 9
			}
		}
		wantW, wantH := (e.Width()+4)*3, e.Height()*rowH+2*quietY
		if img.Bounds().Dx() != wantW || img.Bounds().Dy() != wantH {
			t.Fatalf("%s: image %v, want %d x %d", typ, img.Bounds(), wantW, wantH)
		}

		for y := 0; y < e.Height(); y++ {
			for x := 0; x < e.Width(); x++ {
				want := bg
				if e.Dark(x, y) {
					want = fg
				}
				// Sample the middle of the module.
				px, py := 6+x*3+1, quietY+y*rowH+rowH/2
				r, g, bl, _ := img.At(px, py).RGBA()
				if uint8(r>>8) != want.R || uint8(g>>8) != want.G || uint8(bl>>8) != want.B {
					t.Fatalf("%s: module (%d,%d) is %v, want %v", typ, x, y, img.At(px, py), want)
				}
			}
		}
		// The quiet zone has the background color.
		if r, _, _, _ := img.At(0, 0).RGBA(); uint8(r>>8) != bg.R {
			t.Errorf("%s: the quiet zone is not the background", typ)
		}
	}
}

func TestPNGTransparentBackground(t *testing.T) {
	b, err := barcode.New(barcode.Code128).Background(barcode.Transparent()).PNG("A")
	if err != nil {
		t.Fatal(err)
	}
	img := decodePNG(t, b)
	if _, _, _, a := img.At(0, 0).RGBA(); a != 0 {
		t.Errorf("the corner alpha is %d, want transparent", a)
	}
}

func TestImage(t *testing.T) {
	img, err := barcode.New(barcode.QR).Image("hello")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := img.(*image.Paletted); !ok || img.Bounds() != image.Rect(0, 0, 116, 116) {
		t.Errorf("image %T %v", img, img.Bounds())
	}
	if _, err := barcode.New(barcode.QR).Image(""); !errors.Is(err, barcode.ErrInvalidData) {
		t.Errorf("Image(empty): %v", err)
	}
}

func TestHTML(t *testing.T) {
	html, err := barcode.New(barcode.Code128).ModuleWidth(2).Height(50).QuietZone(1).HTML("A")
	if err != nil {
		t.Fatal(err)
	}

	// 11*3 + 13 = 46 modules, 2px each, plus 2 * 2px quiet zone.
	want := `<div style="font-size:0;position:relative;width:96px;height:50px;background-color:#ffffff">`
	if !strings.HasPrefix(html, want) || !strings.HasSuffix(html, "</div>") {
		t.Errorf("container:\n%s", html)
	}
	// Code 128 always starts with a bar: left = quiet zone.
	if !strings.Contains(html, `<div style="background-color:#000000;width:4px;height:50px;position:absolute;left:2px;top:0px"></div>`) {
		t.Errorf("first bar missing:\n%s", html)
	}

	transparent, _ := barcode.New(barcode.Code128).Background(barcode.Transparent()).Foreground(barcode.MustColor("#ff000080")).HTML("A")
	if strings.Contains(transparent, ";background-color:#ffffff") || !strings.Contains(transparent, "rgba(255,0,0,0.502)") {
		t.Errorf("transparent background and alpha foreground:\n%.200s", transparent)
	}

	qr, _ := barcode.New(barcode.QR).HTML("x")
	if strings.Count(qr, "<div") < 20 {
		t.Error("a QR code needs many module divs")
	}
	if _, err := barcode.New(barcode.EAN13).HTML("1"); !errors.Is(err, barcode.ErrInvalidData) {
		t.Errorf("HTML: %v", err)
	}
}

func TestOptionDefaultsAndReset(t *testing.T) {
	base := barcode.New(barcode.Code128)
	def, _ := base.SVGInline("A")

	reset, _ := base.ModuleWidth(9).Height(9).QuietZone(9).ModuleWidth(0).Height(-5).QuietZone(-1).SVGInline("A")
	if reset != def {
		t.Error("zero or negative values must restore the defaults")
	}

	if doc := parseSVG(t, def); doc.Height != 60+16 || doc.Width != (46+20)*2 {
		t.Errorf("defaults: %d x %d", doc.Width, doc.Height)
	}

	// The original is not modified by option calls.
	_ = base.ModuleWidth(10).Foreground(barcode.RGB(255, 0, 0))
	again, _ := base.SVGInline("A")
	if again != def {
		t.Error("a Generator must be immutable")
	}

	// QuietZone(0) differs from the default.
	none, _ := base.QuietZone(0).SVGInline("A")
	if none == def {
		t.Error("QuietZone(0) must remove the quiet zone")
	}
}

func TestImageTooLarge(t *testing.T) {
	huge := barcode.New(barcode.Code128).ModuleWidth(5000).Height(5000)
	for name, fn := range map[string]func() error{
		"SVG":  func() error { _, err := huge.SVG("A"); return err },
		"PNG":  func() error { _, err := huge.PNG("A"); return err },
		"HTML": func() error { _, err := huge.HTML("A"); return err },
		"IMG":  func() error { _, err := huge.Image("A"); return err },
		"opt":  func() error { _, err := barcode.New(barcode.Code128).ModuleWidth(1 << 40).SVG("A"); return err },
		"qz":   func() error { _, err := barcode.New(barcode.Code128).QuietZone(1 << 40).SVG("A"); return err },
	} {
		if err := fn(); !errors.Is(err, barcode.ErrImageTooLarge) {
			t.Errorf("%s: %v, want ErrImageTooLarge", name, err)
		}
	}
}

func TestEveryTypeRendersEveryFormat(t *testing.T) {
	for typ, data := range samples() {
		g := barcode.New(typ)
		if s, err := g.SVG(data); err != nil || parseSVG(t, s).Width == 0 {
			t.Errorf("%s SVG: %v", typ, err)
		}
		if b, err := g.PNG(data); err != nil || decodePNG(t, b).Bounds().Dx() == 0 {
			t.Errorf("%s PNG: %v", typ, err)
		}
		if h, err := g.HTML(data); err != nil || !strings.HasPrefix(h, "<div ") {
			t.Errorf("%s HTML: %v", typ, err)
		}
	}
}

func TestConcurrentUse(t *testing.T) {
	g := barcode.New(barcode.Code128).Height(30)

	var wg sync.WaitGroup
	for i := range 16 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			local := g.ModuleWidth(1 + i%3)
			if _, err := local.SVG("CONCURRENT"); err != nil {
				t.Error(err)
			}
			if _, err := local.PNG("CONCURRENT"); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
}
