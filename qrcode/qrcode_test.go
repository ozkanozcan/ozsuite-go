package qrcode_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"flag"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/ozkanozcan/ozsuite-go/qrcode"
)

// The decode tests render a code, read the modules back from the SVG or PNG
// and run them through the test decoder in decode_test.go.

func mustMatrix(t *testing.T, b qrcode.Builder, data string) *qrcode.Matrix {
	t.Helper()

	m, err := b.Matrix(data)
	if err != nil {
		t.Fatalf("Matrix(%q): %v", data, err)
	}

	return m
}

func TestMatrixDecodesBackToTheInput(t *testing.T) {
	tests := []struct {
		name  string
		data  string
		level qrcode.ErrorCorrection
		mode  string
		ver   int
	}{
		{"alphanumeric", "HELLO WORLD", qrcode.Quartile, "alphanumeric", 1},
		{"numeric", "0123456789012345", qrcode.Low, "numeric", 1},
		{"byte", "https://go.dev", qrcode.Medium, "byte", 1},
		{"byte with high level", "hi!", qrcode.High, "byte", 1},
		{"utf-8", "caf\u00e9 \u20ac", qrcode.Medium, "byte", 1},
		{"wifi payload", qrcode.WiFi{SSID: "Office", Password: "s3cret"}.String(), qrcode.Low, "byte", 2},
		{"version 2", "https://laravel.com/go", qrcode.Medium, "byte", 2},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := mustMatrix(t, qrcode.New().ErrorCorrection(tt.level), tt.data)

			got, err := decodeRows(rowsOfMatrix(m))
			if err != nil {
				t.Fatal(err)
			}

			if got.Text != tt.data {
				t.Errorf("text = %q, want %q", got.Text, tt.data)
			}
			if got.EC != tt.level {
				t.Errorf("format information says level %v, want %v", got.EC, tt.level)
			}
			if got.Version != tt.ver || m.Version() != tt.ver {
				t.Errorf("version = %d (matrix %d), want %d", got.Version, m.Version(), tt.ver)
			}
			if m.Width() != 17+4*tt.ver {
				t.Errorf("width = %d, want %d", m.Width(), 17+4*tt.ver)
			}
			if len(got.Modes) != 1 || got.Modes[0] != tt.mode {
				t.Errorf("modes = %v, want [%s]", got.Modes, tt.mode)
			}
		})
	}
}

func TestMatrixHasTheFixedPatterns(t *testing.T) {
	m := mustMatrix(t, qrcode.New(), "fixed patterns")
	n := m.Width()

	finder := func(ox, oy int) {
		t.Helper()

		for dy := 0; dy < 7; dy++ {
			for dx := 0; dx < 7; dx++ {
				ring := dx == 0 || dx == 6 || dy == 0 || dy == 6
				core := dx >= 2 && dx <= 4 && dy >= 2 && dy <= 4
				if got := m.IsDark(ox+dx, oy+dy); got != (ring || core) {
					t.Fatalf("finder at (%d,%d): module (%d,%d) = %v", ox, oy, dx, dy, got)
				}
			}
		}
	}

	finder(0, 0)
	finder(n-7, 0)
	finder(0, n-7)

	for i := 8; i < n-8; i++ {
		want := i%2 == 0
		if m.IsDark(i, 6) != want || m.IsDark(6, i) != want {
			t.Fatalf("timing pattern broken at %d", i)
		}
	}

	if !m.IsDark(8, n-8) {
		t.Error("the dark module is missing")
	}

	if m.IsDark(-1, 0) || m.IsDark(0, n) || m.IsDark(n, n) {
		t.Error("positions outside the matrix must be light")
	}
}

func TestEveryErrorCorrectionLevelWritesItsFormatBits(t *testing.T) {
	for _, level := range []qrcode.ErrorCorrection{qrcode.Low, qrcode.Medium, qrcode.Quartile, qrcode.High} {
		got, err := decodeRows(rowsOfMatrix(mustMatrix(t, qrcode.New().ErrorCorrection(level), "level")))
		if err != nil {
			t.Fatal(err)
		}

		if got.EC != level || got.Text != "level" {
			t.Errorf("level %v: decoded %+v", level, got)
		}
	}
}

func TestForcedVersions(t *testing.T) {
	for _, v := range []int{1, 5, 10, 40} {
		m := mustMatrix(t, qrcode.New().Version(v), "a")
		if m.Version() != v || m.Width() != 17+4*v {
			t.Errorf("Version(%d): got version %d, width %d", v, m.Version(), m.Width())
		}
	}

	if _, err := qrcode.New().Version(1).ErrorCorrection(qrcode.Low).Matrix(strings.Repeat("a", 100)); !errors.Is(err, qrcode.ErrEncode) {
		t.Errorf("data too long for version 1: got %v, want ErrEncode", err)
	}

	for _, v := range []int{-1, 41} {
		if _, err := qrcode.New().Version(v).Matrix("a"); !errors.Is(err, qrcode.ErrInvalidVersion) {
			t.Errorf("Version(%d): got %v, want ErrInvalidVersion", v, err)
		}
	}

	if m := mustMatrix(t, qrcode.New().Version(5).Version(0), "a"); m.Version() != 1 {
		t.Errorf("Version(0) should restore the automatic choice, got version %d", m.Version())
	}
}

func TestCapacityLimits(t *testing.T) {
	big := strings.Repeat("1", 7089) // the numeric maximum at level L
	m := mustMatrix(t, qrcode.New().ErrorCorrection(qrcode.Low), big)
	if m.Version() != 40 {
		t.Errorf("7089 digits at L should need version 40, got %d", m.Version())
	}

	if _, err := qrcode.New().ErrorCorrection(qrcode.Low).Matrix(big + "1"); !errors.Is(err, qrcode.ErrEncode) {
		t.Errorf("one digit more: got %v, want ErrEncode", err)
	}
	if _, err := qrcode.New().Matrix(""); !errors.Is(err, qrcode.ErrEmptyData) {
		t.Errorf("empty data: got %v, want ErrEmptyData", err)
	}
}

func TestEncodings(t *testing.T) {
	latin := qrcode.New().Encoding(qrcode.EncodingISO88591)
	got, err := decodeRows(rowsOfMatrix(mustMatrix(t, latin, "caf\u00e9")))
	if err != nil {
		t.Fatal(err)
	}
	if got.Text != "caf\xe9" {
		t.Errorf("Latin-1 text decoded as %q, want the single byte 0xe9", got.Text)
	}

	got, err = decodeRows(rowsOfMatrix(mustMatrix(t, qrcode.New(), "caf\u00e9")))
	if err != nil {
		t.Fatal(err)
	}
	if got.Text != "caf\u00e9" {
		t.Errorf("UTF-8 text decoded as %q", got.Text)
	}

	for _, tt := range []struct {
		name string
		enc  qrcode.Encoding
		data string
	}{
		{"euro in Latin-1", qrcode.EncodingISO88591, "5 \u20ac"},
		{"e acute in ASCII", qrcode.EncodingASCII, "caf\u00e9"},
	} {
		if _, err := qrcode.New().Encoding(tt.enc).Matrix(tt.data); !errors.Is(err, qrcode.ErrUnsupportedCharacter) {
			t.Errorf("%s: got %v, want ErrUnsupportedCharacter", tt.name, err)
		}
	}

	// Japanese text stays UTF-8 bytes instead of being converted.
	got, err = decodeRows(rowsOfMatrix(mustMatrix(t, qrcode.New().ErrorCorrection(qrcode.Low), "\u65e5\u672c")))
	if err != nil || got.Text != "\u65e5\u672c" {
		t.Errorf("Japanese text decoded as %q (%v)", got.Text, err)
	}
}

func TestSVGStructure(t *testing.T) {
	svg, err := qrcode.New().Size(256).Margin(2).ForegroundHex("#1d4ed8").SVG("HELLO")
	if err != nil {
		t.Fatal(err)
	}

	for _, want := range []string{
		"<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n<svg ",
		`width="256" height="256"`,
		`viewBox="0 0 25 25"`, // 21 modules and a margin of 2 on each side
		`<rect width="25" height="25" fill="#ffffff"/>`,
		`<path fill="#1d4ed8" d="M`,
		`shape-rendering="crispEdges"`,
	} {
		if !strings.Contains(svg, want) {
			t.Errorf("SVG lacks %q:\n%.300s", want, svg)
		}
	}

	if !strings.HasSuffix(svg, "</svg>\n") {
		t.Error("the document should end with </svg> and a newline")
	}

	inline, _ := qrcode.New().SVGInline("HELLO")
	if !strings.HasPrefix(inline, "<svg ") || !strings.HasSuffix(inline, "</svg>") {
		t.Errorf("inline SVG should be the bare element, got %.60s", inline)
	}
}

func TestSVGColors(t *testing.T) {
	transparent, _ := qrcode.New().Background(qrcode.Transparent).SVG("x")
	if strings.Contains(transparent, "<rect") {
		t.Error("a transparent background must not draw a rect")
	}

	translucent, _ := qrcode.New().Foreground(qrcode.RGBA(255, 0, 0, 128)).SVG("x")
	if !strings.Contains(translucent, `fill="#ff0000" fill-opacity="0.502"`) {
		t.Errorf("alpha should become fill-opacity:\n%.300s", translucent)
	}
}

func TestSVGRoundTripsThroughTheDecoder(t *testing.T) {
	for _, margin := range []int{0, 1, 4} {
		for _, style := range []qrcode.Style{qrcode.StyleSquare, qrcode.StyleDot} {
			b := qrcode.New().Margin(margin).Style(style)

			svg, err := b.SVG("https://go.dev/doc")
			if err != nil {
				t.Fatal(err)
			}

			got, err := decodeRows(rowsOfSVG(t, svg, margin))
			if err != nil || got.Text != "https://go.dev/doc" {
				t.Errorf("margin %d, %v: decoded %q (%v)", margin, style, got.Text, err)
			}
		}
	}
}

func TestDotStyleKeepsSquareFinderPatterns(t *testing.T) {
	svg, _ := qrcode.New().Style(qrcode.StyleDot).SVG("dots")

	if !strings.Contains(svg, "a.5,.5 0 1,0 1,0") {
		t.Error("dot style should draw arcs")
	}
	if !strings.Contains(svg, "h7v1h-7z") {
		t.Error("the finder pattern's outer row should stay a 7 module run")
	}
}

func TestPNGHasTheExactSizeAndDecodes(t *testing.T) {
	for _, size := range []int{150, 300, 301, 512} {
		for _, style := range []qrcode.Style{qrcode.StyleSquare, qrcode.StyleDot} {
			b := qrcode.New().Size(size).Style(style)

			data, err := b.PNG("https://go.dev/doc")
			if err != nil {
				t.Fatal(err)
			}

			if !bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n")) {
				t.Fatal("not a PNG")
			}

			cfg, err := png.DecodeConfig(bytes.NewReader(data))
			if err != nil || cfg.Width != size || cfg.Height != size {
				t.Fatalf("size %d: got %dx%d (%v)", size, cfg.Width, cfg.Height, err)
			}

			got, err := decodeRows(rowsOfPNG(t, data, 4, 21+4))
			if err != nil || got.Text != "https://go.dev/doc" {
				t.Errorf("size %d %v: decoded %q (%v)", size, style, got.Text, err)
			}
		}
	}
}

func TestPNGColorsAndTransparency(t *testing.T) {
	data, err := qrcode.New().Size(200).Foreground(qrcode.RGB(255, 0, 0)).Background(qrcode.RGB(0, 0, 255)).PNG("x")
	if err != nil {
		t.Fatal(err)
	}

	img, _ := png.Decode(bytes.NewReader(data))
	if got := color.NRGBAModel.Convert(img.At(0, 0)).(color.NRGBA); got != (color.NRGBA{0, 0, 255, 255}) {
		t.Errorf("corner (margin) pixel = %v, want the blue background", got)
	}

	red := false
	for y := 0; y < 200 && !red; y++ {
		for x := 0; x < 200; x++ {
			if c := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA); c == (color.NRGBA{255, 0, 0, 255}) {
				red = true

				break
			}
		}
	}
	if !red {
		t.Error("no foreground pixel found")
	}

	data, _ = qrcode.New().Size(200).Background(qrcode.Transparent).PNG("x")
	img, _ = png.Decode(bytes.NewReader(data))
	if _, _, _, a := img.At(0, 0).RGBA(); a != 0 {
		t.Errorf("a transparent background should give alpha 0, got %d", a)
	}
}

func TestPNGSizeTooSmall(t *testing.T) {
	_, err := qrcode.New().Size(20).PNG("x") // 21 modules plus a margin of 4 on each side need 29 pixels
	if !errors.Is(err, qrcode.ErrSizeTooSmall) {
		t.Fatalf("got %v, want ErrSizeTooSmall", err)
	}

	var sizeErr *qrcode.SizeError
	if !errors.As(err, &sizeErr) || sizeErr.Size != 20 || sizeErr.Minimum != 29 {
		t.Errorf("SizeError = %+v, want Size 20 and Minimum 29", sizeErr)
	}

	if _, err := qrcode.New().Size(20).SVG("x"); err != nil {
		t.Errorf("SVG scales to any size, got %v", err)
	}
}

func logoImage(t *testing.T, kind string) []byte {
	t.Helper()

	img := image.NewNRGBA(image.Rect(0, 0, 40, 20))
	for y := 0; y < 20; y++ {
		for x := 0; x < 40; x++ {
			img.SetNRGBA(x, y, color.NRGBA{0, 128, 255, 255})
		}
	}

	var out bytes.Buffer

	switch kind {
	case "png":
		_ = png.Encode(&out, img)
	case "jpeg":
		_ = jpeg.Encode(&out, img, nil)
	case "gif":
		_ = gif.Encode(&out, img, nil)
	}

	return out.Bytes()
}

func TestLogoIsMergedIntoTheCenterOfAPNG(t *testing.T) {
	plain := qrcode.New().Size(500)
	withLogo := plain.Logo(logoImage(t, "png"))

	a, err := plain.ErrorCorrection(qrcode.High).PNG("https://example.com")
	if err != nil {
		t.Fatal(err)
	}
	b, err := withLogo.PNG("https://example.com")
	if err != nil {
		t.Fatal(err)
	}

	imgA, _ := png.Decode(bytes.NewReader(a))
	imgB, _ := png.Decode(bytes.NewReader(b))

	if got := color.NRGBAModel.Convert(imgB.At(250, 250)).(color.NRGBA); got != (color.NRGBA{0, 128, 255, 255}) {
		t.Errorf("center pixel = %v, want the logo color", got)
	}

	// The default level is H with a logo, so outside the logo the two images match.
	// 29 modules at 500 px is scale 17; the code is 21+8 modules wide, the logo
	// covers at most 20% of the 21 module code width, around the center.
	differs := 0
	for y := 0; y < 500; y++ {
		for x := 0; x < 500; x++ {
			inLogo := x >= 190 && x < 310 && y >= 215 && y < 285
			if !inLogo && imgA.At(x, y) != imgB.At(x, y) {
				t.Fatalf("pixel (%d,%d) differs outside the logo area", x, y)
			}
			if inLogo && imgA.At(x, y) != imgB.At(x, y) {
				differs++
			}
		}
	}
	if differs == 0 {
		t.Error("the logo changed nothing")
	}
}

func TestLogoRaisesTheLevelToHUnlessChosen(t *testing.T) {
	logo := logoImage(t, "png")
	plainM := mustMatrix(t, qrcode.New(), "tiny")
	logoM := mustMatrix(t, qrcode.New().Logo(logo), "tiny")
	chosen := mustMatrix(t, qrcode.New().Logo(logo).ErrorCorrection(qrcode.Low), "tiny")

	if reflect.DeepEqual(rowsOfMatrix(plainM), rowsOfMatrix(logoM)) {
		t.Error("a logo should change the level and so the matrix")
	}

	if !reflect.DeepEqual(rowsOfMatrix(chosen), rowsOfMatrix(mustMatrix(t, qrcode.New().ErrorCorrection(qrcode.Low), "tiny"))) {
		t.Error("an explicit level must win over the logo default")
	}
}

func TestLogoFormatsAndErrors(t *testing.T) {
	for _, kind := range []string{"png", "jpeg", "gif"} {
		if _, err := qrcode.New().Size(400).Logo(logoImage(t, kind)).PNG("x"); err != nil {
			t.Errorf("%s logo: %v", kind, err)
		}
	}

	if _, err := qrcode.New().Logo([]byte("not an image")).PNG("x"); !errors.Is(err, qrcode.ErrInvalidLogo) {
		t.Errorf("garbage logo: got %v, want ErrInvalidLogo", err)
	}

	for _, ratio := range []float64{0, -1, 0.31, 1} {
		if _, err := qrcode.New().Logo(logoImage(t, "png")).LogoRatio(ratio).PNG("x"); !errors.Is(err, qrcode.ErrInvalidLogo) {
			t.Errorf("ratio %v: got %v, want ErrInvalidLogo", ratio, err)
		}
	}

	if _, err := qrcode.New().Logo(logoImage(t, "png")).LogoRatio(0.3).PNG("x"); err != nil {
		t.Errorf("ratio 0.3 is the allowed maximum: %v", err)
	}

	// A small file that claims a huge image must be refused before decoding.
	huge := image.NewPaletted(image.Rect(0, 0, 5000, 5000), color.Palette{color.Black, color.White})
	var bomb bytes.Buffer
	_ = png.Encode(&bomb, huge)
	if _, err := qrcode.New().Logo(bomb.Bytes()).PNG("x"); !errors.Is(err, qrcode.ErrInvalidLogo) {
		t.Errorf("oversized logo: got %v, want ErrInvalidLogo", err)
	}

	// SVG ignores the logo, even an unreadable one.
	if _, err := qrcode.New().Logo([]byte("junk")).SVG("x"); err != nil {
		t.Errorf("SVG should ignore the logo: %v", err)
	}
}

func TestLogoBytesAreCopied(t *testing.T) {
	logo := logoImage(t, "png")
	b := qrcode.New().Size(400).Logo(logo)

	for i := range logo {
		logo[i] = 0
	}

	if _, err := b.PNG("x"); err != nil {
		t.Errorf("changing the caller's slice must not affect the builder: %v", err)
	}
}

func TestOutputFormats(t *testing.T) {
	b := qrcode.New().Size(120)

	svg, _ := b.SVG("hello")
	gen, err := b.Generate("hello")
	if err != nil || string(gen) != svg {
		t.Errorf("Generate defaults to SVG: %v", err)
	}
	if b.ContentType() != "image/svg+xml" || b.Format(qrcode.FormatPNG).ContentType() != "image/png" {
		t.Error("ContentType should follow the format")
	}

	pngBytes, _ := b.PNG("hello")
	gen, _ = b.Format(qrcode.FormatPNG).Generate("hello")
	if !bytes.Equal(gen, pngBytes) {
		t.Error("Generate with the png format should equal PNG")
	}

	var buf bytes.Buffer
	if err := b.Format(qrcode.FormatPNG).Write(&buf, "hello"); err != nil || !bytes.Equal(buf.Bytes(), pngBytes) {
		t.Errorf("Write: %v", err)
	}

	uri, err := b.DataURI("hello")
	if err != nil || !strings.HasPrefix(uri, "data:image/svg+xml;base64,") {
		t.Fatalf("DataURI = %.40s (%v)", uri, err)
	}
	raw, _ := base64.StdEncoding.DecodeString(strings.TrimPrefix(uri, "data:image/svg+xml;base64,"))
	if string(raw) != svg {
		t.Error("the SVG data URI should decode to the SVG")
	}

	uri, _ = b.PNGDataURI("hello")
	if !strings.HasPrefix(uri, "data:image/png;base64,iVBORw0KGgo") {
		t.Errorf("PNGDataURI = %.60s", uri)
	}

	uri, _ = b.Format(qrcode.FormatPNG).SVGDataURI("hello")
	if !strings.HasPrefix(uri, "data:image/svg+xml;base64,") {
		t.Errorf("SVGDataURI = %.60s", uri)
	}
}

func TestBuilderIsImmutable(t *testing.T) {
	base := qrcode.New()
	small := base.Size(100)

	a, _ := base.SVG("x")
	b, _ := small.SVG("x")

	if !strings.Contains(a, `width="300"`) || !strings.Contains(b, `width="100"`) {
		t.Error("an option method must return a copy and leave the receiver alone")
	}

	bad := base.ForegroundHex("nope")
	if base.Validate() != nil {
		t.Error("the receiver must not pick up the copy's error")
	}
	if err := bad.Validate(); !errors.Is(err, qrcode.ErrInvalidColor) {
		t.Errorf("got %v, want ErrInvalidColor", err)
	}
}

func TestOptionErrorsAreRemembered(t *testing.T) {
	tests := []struct {
		name string
		b    qrcode.Builder
		want error
	}{
		{"size zero", qrcode.New().Size(0), qrcode.ErrInvalidSize},
		{"size too big", qrcode.New().Size(qrcode.MaxSize + 1), qrcode.ErrInvalidSize},
		{"negative margin", qrcode.New().Margin(-1), qrcode.ErrInvalidMargin},
		{"margin too big", qrcode.New().Margin(qrcode.MaxMargin + 1), qrcode.ErrInvalidMargin},
		{"bad level", qrcode.New().ErrorCorrection(9), qrcode.ErrInvalidOption},
		{"bad foreground", qrcode.New().ForegroundHex("#12"), qrcode.ErrInvalidColor},
		{"bad background", qrcode.New().BackgroundHex("red"), qrcode.ErrInvalidColor},
		{"bad encoding", qrcode.New().Encoding(0), qrcode.ErrInvalidOption},
		{"bad style", qrcode.New().Style(0), qrcode.ErrInvalidOption},
		{"bad format", qrcode.New().Format(0), qrcode.ErrInvalidOption},
		{"bad version", qrcode.New().Version(41), qrcode.ErrInvalidVersion},
		{"zero value builder", qrcode.Builder{}, qrcode.ErrInvalidSize},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := tt.b.Validate(); !errors.Is(err, tt.want) {
				t.Errorf("Validate: got %v, want %v", err, tt.want)
			}
			if _, err := tt.b.SVG("x"); !errors.Is(err, tt.want) {
				t.Errorf("SVG: got %v, want %v", err, tt.want)
			}
			if _, err := tt.b.PNG("x"); !errors.Is(err, tt.want) {
				t.Errorf("PNG: got %v, want %v", err, tt.want)
			}
			if _, err := tt.b.Matrix("x"); !errors.Is(err, tt.want) {
				t.Errorf("Matrix: got %v, want %v", err, tt.want)
			}
		})
	}

	first := qrcode.New().Size(0).Margin(-1)
	if err := first.Validate(); !errors.Is(err, qrcode.ErrInvalidSize) {
		t.Errorf("the first error should win, got %v", err)
	}
}

func TestOptionBoundariesAreAccepted(t *testing.T) {
	b := qrcode.New().Size(1).Size(qrcode.MaxSize).Margin(0).Margin(qrcode.MaxMargin).Version(40).Version(0)
	if err := b.Validate(); err != nil {
		t.Errorf("boundary values should be valid: %v", err)
	}
}

func TestRenderingIsDeterministic(t *testing.T) {
	b := qrcode.New().Size(200)

	first, _ := b.SVG("repeat")
	second, _ := b.SVG("repeat")
	if first != second {
		t.Error("the same input must give the same SVG")
	}

	p1, _ := b.PNG("repeat")
	p2, _ := b.PNG("repeat")
	if !bytes.Equal(p1, p2) {
		t.Error("the same input must give the same PNG")
	}
}

func TestSharedBuilderIsSafeForConcurrentUse(t *testing.T) {
	b := qrcode.New().Size(200).Logo(logoImage(t, "png"))

	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)

		go func() {
			defer wg.Done()

			if _, err := b.PNG("https://go.dev"); err != nil {
				t.Error(err)
			}
			if _, err := b.SVG("https://go.dev"); err != nil {
				t.Error(err)
			}
		}()
	}

	wg.Wait()
}

// Golden outputs pin the encoder library's version: they change only when
// github.com/yeqown/go-qrcode/v2 or this package's drawing changes.

var update = flag.Bool("update", false, "rewrite the golden files in testdata")

// golden compares got with testdata/name, or rewrites the file with -update.
func golden(t *testing.T, name, got string) {
	t.Helper()

	path := filepath.Join("testdata", name)

	if *update {
		if err := os.MkdirAll("testdata", 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	if got != string(want) {
		t.Errorf("%s changed (run go test -update to accept):\n%s", name, got)
	}
}

func TestGoldenMatrix(t *testing.T) {
	golden(t, "hello-q.matrix", gridString(rowsOfMatrix(mustMatrix(t, qrcode.New().ErrorCorrection(qrcode.Quartile), "HELLO"))))
}

func TestGoldenSVG(t *testing.T) {
	got, err := qrcode.New().Size(100).Margin(1).ErrorCorrection(qrcode.Quartile).SVG("HELLO")
	if err != nil {
		t.Fatal(err)
	}

	golden(t, "hello-q.svg", got)
}

func TestGoldenPNGPixels(t *testing.T) {
	data, err := qrcode.New().Size(145).Margin(1).ErrorCorrection(qrcode.Quartile).Style(qrcode.StyleDot).PNG("HELLO")
	if err != nil {
		t.Fatal(err)
	}

	img, _ := png.Decode(bytes.NewReader(data))
	h := sha256.New()
	for y := 0; y < 145; y++ {
		for x := 0; x < 145; x++ {
			c := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
			h.Write([]byte{c.R, c.G, c.B, c.A})
		}
	}

	if got := hex.EncodeToString(h.Sum(nil)); got != goldenDotPNGPixels {
		t.Errorf("PNG pixels changed: %s", got)
	}
}

const goldenDotPNGPixels = "847fc23c99edf67749235c37ae057467cba1df2ce45e34939e3de763222ccde7"
