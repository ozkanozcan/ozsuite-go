package avatar_test

import (
	"bytes"
	"encoding/base64"
	"errors"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ozkanozcan/ozsuite-go/avatar"
)

func plain() avatar.Avatar { return avatar.New(avatar.MinimalConfig()) }

func decodeURI(t *testing.T, uri string) image.Image {
	t.Helper()

	payload, ok := strings.CutPrefix(uri, "data:image/png;base64,")
	if !ok {
		t.Fatalf("not a PNG data URI: %.40s", uri)
	}

	raw, err := base64.StdEncoding.DecodeString(payload)
	if err != nil {
		t.Fatal(err)
	}

	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}

	return img
}

func nrgba(img image.Image, x, y int) [4]uint8 {
	c := image.NewNRGBA(img.Bounds())
	c.Set(x, y, img.At(x, y))
	p := c.NRGBAAt(x, y)

	return [4]uint8{p.R, p.G, p.B, p.A}
}

func TestInitialsFollowThePHPVectors(t *testing.T) {
	g := avatar.DefaultGenerator{}
	cases := []struct {
		name              string
		length            int
		upper, ascii, rtl bool
		want              string
	}{
		{"Bayu Hendra", 2, false, false, false, "BH"},
		{"Fulan", 2, false, false, false, "Fu"},
		{"Fulan Doe", 2, false, false, false, "FD"},
		{"Joe", 4, false, false, false, "Joe"},
		{"Fulan John Doe", 2, false, false, false, "FJ"},
		{"", 2, false, false, false, ""},
		{"Bāyu", 2, false, false, false, "Bā"},
		{"Bāyu", 2, false, true, false, "Ba"},
		{"sabil", 2, true, false, false, "SA"},
		{"sabil", 2, false, false, true, "as"},
		{"sabil karim", 2, false, false, true, "ks"},
		{"عبدالله عبدالعزيز", 2, false, false, true, "عع"},
		{"adi.budi@laravolt.com", 2, false, false, false, "ab"},
		{"citra@laravolt.com", 2, false, false, false, "ci"},
		{"DANI@laravolt.com", 2, false, false, false, "DA"},
		{"@laravolt", 2, false, false, false, "@l"},
		{"  Joko   Widodo ", 2, false, false, false, "JW"},
		{"   ", 2, false, false, false, ""},
		{"Özkan Özcan", 2, true, false, false, "ÖÖ"},
		{"İstanbul", 2, false, true, false, "Is"},
		{"Bayu Hendra Winata", 3, false, false, false, "BHW"},
		{"Иван Петров", 2, false, true, false, "IP"},
	}

	for _, c := range cases {
		if got := g.Make(c.name, c.length, c.upper, c.ascii, c.rtl); got != c.want {
			t.Errorf("Make(%q) = %q, want %q", c.name, got, c.want)
		}
	}
}

func TestASCII(t *testing.T) {
	for in, want := range map[string]string{"Bāyu": "Bayu", "çağrı": "cagri", "Straße": "Strasse", "Łukasz": "Lukasz", "日本": ""} {
		if got := avatar.ASCII(in); got != want {
			t.Errorf("ASCII(%q) = %q, want %q", in, got, want)
		}
	}
}

func cfg() avatar.Config {
	c := avatar.MinimalConfig()
	c.Backgrounds = []string{"#111111", "#000000"}
	c.Foregrounds = []string{"#000000", "#111111"}

	return c
}

func TestColorsArePickedFromTheByteSum(t *testing.T) {
	a := avatar.New(cfg()).Create("A") // 65 is odd

	if a.Background() != "#000000" || a.Foreground() != "#111111" {
		t.Errorf("A: %s %s", a.Background(), a.Foreground())
	}

	if got := avatar.New(cfg()).Create("AA").Background(); got != "#111111" {
		t.Errorf("AA: %s", got)
	}

	if got := avatar.New(cfg()).Create("AAA").Background(); got != "#000000" {
		t.Errorf("AAA: %s", got)
	}
}

func TestThemeVectors(t *testing.T) {
	c := avatar.MinimalConfig()
	c.Theme = []string{"*"}
	c.Themes = []avatar.NamedTheme{
		{Name: "dark", Theme: avatar.Palette([]string{"#000000", "#111111"}, []string{"#EEEEEE", "#FFFFFF"})},
		{Name: "light", Theme: avatar.Palette([]string{"#FFFFFF", "#EEEEEE"}, []string{"#000000", "#111111"})},
	}

	a := avatar.New(c).Create("Bay") // 284, even
	if a.Background() != "#000000" || a.Foreground() != "#EEEEEE" {
		t.Errorf("Bay: %s %s", a.Background(), a.Foreground())
	}

	l := a.WithTheme("light")
	if l.Background() != "#FFFFFF" || l.Foreground() != "#000000" {
		t.Errorf("light: %s %s", l.Background(), l.Foreground())
	}

	if z := a.WithTheme("zombie"); z.Background() != a.Background() {
		t.Error("an unknown theme changes nothing")
	}

	if z := a.WithThemes("satu", "dua"); z.Background() != "#CCCCCC" {
		t.Error("unknown themes inherit the base")
	}
}

func TestSettersApplyAfterCreate(t *testing.T) {
	a := avatar.New(avatar.DefaultConfig()).Create("Bayu Hendra Winata")

	if a.Initials() != "BH" || a.WithChars(1).Initials() != "B" || a.WithChars(3).Initials() != "BHW" {
		t.Error("chars")
	}
}

func TestSVGMatchesThePHPMarkup(t *testing.T) {
	got := plain().Create("Bayu Hendra").SVG()
	want := `<svg xmlns="http://www.w3.org/2000/svg" width="100" height="100" viewBox="0 0 100 100">` +
		`<circle cx="50" cy="50" r="49.5" stroke="#CCCCCC" stroke-width="1" fill="#CCCCCC" />` +
		`<text font-size="48" fill="#FFFFFF" x="50%" y="50%" dy=".1em" style="line-height:1" alignment-baseline="middle" text-anchor="middle" dominant-baseline="central">BH</text></svg>`

	if got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

func TestSVGSquareResponsiveAndFontFamily(t *testing.T) {
	svg := plain().Create("Susilo Bambang").WithShape(avatar.Square).WithBorder(2, avatar.BorderForeground, 8).
		WithResponsive(true).WithFontFamily("Laravolt").SVG()

	for _, want := range []string{
		`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 100 100">`,
		`<rect x="1" y="1" width="98" height="98" stroke="#FFFFFF" stroke-width="2" rx="8" fill="#CCCCCC" />`,
		`font-size="48" font-family="Laravolt" fill="#FFFFFF"`,
	} {
		if !strings.Contains(svg, want) {
			t.Errorf("SVG lacks %q:\n%s", want, svg)
		}
	}
}

func TestSVGEscapesText(t *testing.T) {
	svg := plain().Create("<b>").WithChars(3).WithBackground(`"><script>`).WithFontFamily("a'b").SVG()

	if strings.Contains(svg, "<script>") || !strings.Contains(svg, "&lt;b&gt;") || !strings.Contains(svg, "a&apos;b") {
		t.Errorf("not escaped: %s", svg)
	}
}

func TestGravatar(t *testing.T) {
	a := plain().Create("uyab@example.net").WithSize(80)
	hash := "0c5cbf5a8762d91d930795a6107b2ce5814a6ab26e60c7ec6b75bc81c7dfe3ee"

	if got := a.Gravatar(); got != "https://www.gravatar.com/avatar/"+hash+"?s=80" {
		t.Error(got)
	}

	got := a.GravatarWith(map[string]string{"d": "identicon", "r": "pg", "s": "100"})
	if got != "https://www.gravatar.com/avatar/"+hash+"?d=identicon&r=pg&s=100" {
		t.Error(got)
	}

	if plain().Create("  UYAB@Example.NET ").Gravatar() != a.WithSize(100).Gravatar() {
		t.Error("trim and lowercase")
	}
}

func TestEmptyNamePicksSomethingValid(t *testing.T) {
	a := avatar.New(avatar.DefaultConfig()).Create("")
	if !strings.HasPrefix(a.Background(), "#") || a.Initials() != "" {
		t.Error("empty name")
	}
}

func TestCacheKeyChangesWithThePicture(t *testing.T) {
	a := avatar.New(avatar.DefaultConfig()).Create("Citra")

	if a.CacheKey() == a.WithSize(64).CacheKey() || a.CacheKey() == a.Create("Citra Dewi").CacheKey() {
		t.Error("key must change")
	}

	if !strings.HasPrefix(a.CacheKey(), "avatar_") || len(a.CacheKey()) != len("avatar_")+32 {
		t.Error(a.CacheKey())
	}
}

func TestMissingFontPathsAreIgnored(t *testing.T) {
	a := plain().WithFont(avatar.FontFile("/does/not/exist.ttf"))
	if !a.Font().IsEmbedded() {
		t.Error("font")
	}
}

func TestBase64IsAValidPNG(t *testing.T) {
	uri, err := plain().Create("Citra").WithDimension(5, 5).Base64()
	if err != nil {
		t.Fatal(err)
	}

	if b := decodeURI(t, uri).Bounds(); b.Dx() != 5 || b.Dy() != 5 {
		t.Error(b)
	}
}

func TestShapesAndBorders(t *testing.T) {
	flat := plain().Create("").WithBackground("#ff0000").WithBorder(0, avatar.BorderBackground, 0)
	img, err := flat.Render()
	if err != nil {
		t.Fatal(err)
	}

	if nrgba(img, 0, 0)[3] != 0 || nrgba(img, 50, 50) != [4]uint8{255, 0, 0, 255} {
		t.Error("circle corners and middle")
	}

	sq := plain().Create("").WithShape(avatar.Square).WithBackground("#ff0000").WithBorder(4, "#00ff00", 0)
	img, _ = sq.Render()

	if nrgba(img, 1, 50) != [4]uint8{0, 255, 0, 255} || nrgba(img, 0, 0) != [4]uint8{0, 255, 0, 255} || nrgba(img, 50, 50) != [4]uint8{255, 0, 0, 255} {
		t.Errorf("square border: %v %v", nrgba(img, 1, 50), nrgba(img, 0, 0))
	}

	round := plain().Create("").WithShape(avatar.Square).WithBackground("#ff0000").WithBorder(0, avatar.BorderBackground, 30)
	img, _ = round.Render()

	if nrgba(img, 0, 0)[3] != 0 || nrgba(img, 50, 0)[3] != 255 {
		t.Error("radius")
	}

	fgb := plain().Create("").WithBackground("#000000").WithForeground("#0000ff").WithBorder(6, avatar.BorderForeground, 0)
	img, _ = fgb.Render()

	if nrgba(img, 50, 2) != [4]uint8{0, 0, 255, 255} || nrgba(img, 50, 50) != [4]uint8{0, 0, 0, 255} {
		t.Error("foreground border")
	}
}

func bright(img *image.NRGBA) (n, minX, maxX, minY, maxY int) {
	minX, minY = 1<<30, 1<<30

	for y := range img.Bounds().Dy() {
		for x := range img.Bounds().Dx() {
			p := img.NRGBAAt(x, y)
			if p.A == 255 && p.R > 200 && p.G > 200 && p.B > 200 {
				n++
				minX, maxX = min(minX, x), max(maxX, x)
				minY, maxY = min(minY, y), max(maxY, y)
			}
		}
	}

	return
}

func TestInitialsAreDrawnAndCentered(t *testing.T) {
	img, err := plain().Create("Bayu Hendra").WithBackground("#000000").WithForeground("#ffffff").WithSize(200).WithFontSize(96).Render()
	if err != nil {
		t.Fatal(err)
	}

	n, x0, x1, y0, y1 := bright(img)
	if n < 300 {
		t.Fatalf("glyph pixels: %d", n)
	}

	if d := x0 + x1 - 199; d < -3 || d > 3 {
		t.Errorf("horizontal %d..%d", x0, x1)
	}

	if d := y0 + y1 - 199; d < -3 || d > 3 {
		t.Errorf("vertical %d..%d", y0, y1)
	}
}

func TestNoInitialsMeansNoText(t *testing.T) {
	img, _ := plain().Create("   ").WithBackground("#000000").WithForeground("#ffffff").Render()
	if n, _, _, _, _ := bright(img); n != 0 {
		t.Error("text drawn")
	}
}

func TestOtherScriptsHaveGlyphs(t *testing.T) {
	for _, name := range []string{"Çağrı Şen", "Иван Петров", "Αλέξης Παπά", "Łukasz Żółć"} {
		img, err := plain().Create(name).WithBackground("#000000").WithForeground("#ffffff").Render()
		if err != nil {
			t.Fatal(err)
		}

		if n, _, _, _, _ := bright(img); n < 100 {
			t.Errorf("%s: %d", name, n)
		}
	}
}

func TestRTLDoesNotBreakRendering(t *testing.T) {
	a := plain().Create("عبدالله عبدالعزيز").WithRTL(true)
	if a.Initials() != "عع" {
		t.Error(a.Initials())
	}

	if _, err := a.PNG(); err != nil {
		t.Error(err)
	}
}

func TestTypedErrors(t *testing.T) {
	if _, err := plain().Create("A").WithBackground("nope").PNG(); !errors.Is(err, avatar.ErrInvalidColor) {
		t.Error(err)
	}

	if _, err := plain().Create("A").WithDimension(0, 10).PNG(); !errors.Is(err, avatar.ErrInvalidDimension) {
		t.Error(err)
	}

	if _, err := plain().Create("A").WithDimension(10, 5000).PNG(); !errors.Is(err, avatar.ErrInvalidDimension) {
		t.Error(err)
	}

	if _, err := plain().Create("Ab").WithFont(avatar.FontData([]byte{1, 2, 3})).PNG(); !errors.Is(err, avatar.ErrFont) {
		t.Error(err)
	}

	if _, err := avatar.ParseFormat("bmp"); !errors.Is(err, avatar.ErrUnsupportedFormat) {
		t.Error(err)
	}
}

func TestBase64UsesTheCache(t *testing.T) {
	cache := avatar.NewMemoryCache()
	a := avatar.New(avatar.DefaultConfig()).WithCache(cache).Create("Citra")

	first, err := a.Base64()
	if err != nil {
		t.Fatal(err)
	}

	if got, ok := cache.Get(a.CacheKey()); !ok || got != first || cache.Len() != 1 {
		t.Error("not cached")
	}

	if second, _ := a.Base64(); second != first {
		t.Error("second call differs")
	}

	_, _ = a.Create("Dewi").Base64()

	if cache.Len() != 2 {
		t.Error("separate entry")
	}
}

func TestACachedValueThatIsNotAPNGIsIgnored(t *testing.T) {
	cache := avatar.NewMemoryCache()
	a := avatar.New(avatar.DefaultConfig()).WithCache(cache).Create("Citra")
	cache.Put(a.CacheKey(), `O:8:"DataUri":0:{}`, 0)

	uri, err := a.Base64()
	if err != nil || !strings.HasPrefix(uri, "data:image/png;base64,iVBOR") {
		t.Error(uri, err)
	}
}

func TestDisabledCacheStoresNothing(t *testing.T) {
	cache := avatar.NewMemoryCache()
	c := avatar.DefaultConfig()
	c.Cache.Enabled = false

	if _, err := avatar.New(c).WithCache(cache).Create("Citra").Base64(); err != nil || cache.Len() != 0 {
		t.Error("cache used")
	}
}

func TestSaveWritesPNGAndJPEG(t *testing.T) {
	dir := t.TempDir()
	a := avatar.New(avatar.DefaultConfig()).Create("Susilo Bambang Yudhoyono")

	if _, err := a.Save(filepath.Join(dir, "nested", "sample.png")); err != nil {
		t.Fatal(err)
	}

	if _, err := a.SaveQuality(filepath.Join(dir, "sample.jpg"), 100); err != nil {
		t.Fatal(err)
	}

	p, _ := os.ReadFile(filepath.Join(dir, "nested", "sample.png"))
	j, _ := os.ReadFile(filepath.Join(dir, "sample.jpg"))

	if !bytes.HasPrefix(p, []byte("\x89PNG\r\n\x1a\n")) || !bytes.HasPrefix(j, []byte{0xff, 0xd8}) {
		t.Error("magic bytes")
	}
}

func TestExportResponsiveSizes(t *testing.T) {
	dir := t.TempDir()
	a := avatar.New(avatar.DefaultConfig()).Create("Bayu Hendra")

	files, err := a.ExportResponsiveSizes(filepath.Join(dir, "bayu.png"), []avatar.ResponsiveSize{
		{Name: "small", Width: 32},
		{Name: "wide", Width: 64, Height: 48, FontSize: 20},
	}, avatar.FormatPNG)
	if err != nil || len(files) != 2 || filepath.Base(files[0].Path) != "bayu_small.png" {
		t.Fatal(files, err)
	}

	raw, _ := os.ReadFile(files[1].Path)

	cfg, err := png.DecodeConfig(bytes.NewReader(raw))
	if err != nil || cfg.Width != 64 || cfg.Height != 48 || a.Width() != 100 {
		t.Error(cfg, err)
	}
}

func TestBulkExportAndSanitize(t *testing.T) {
	dir := t.TempDir()

	files, err := avatar.New(avatar.DefaultConfig()).BulkExport([]string{"Ada Lovelace", "a/b:c"}, dir, avatar.FormatPNG, avatar.ExportOptions{})
	if err != nil || len(files) != 2 {
		t.Fatal(files, err)
	}

	if base := filepath.Base(files[1].Path); !strings.HasPrefix(base, "a_b_c_") || !strings.HasSuffix(base, ".png") {
		t.Error(base)
	}

	for in, want := range map[string]string{`a/b\c:d*e?f"g<h>i|j`: "a_b_c_d_e_f_g_h_i_j", "__a___b__": "a_b", strings.Repeat("x", 150): strings.Repeat("x", 100)} {
		if got := avatar.SanitizeFilename(in); got != want {
			t.Errorf("sanitize %q = %q", in, got)
		}
	}
}

func TestSpriteSheet(t *testing.T) {
	dir := t.TempDir()
	sheet, err := plain().Create("").WithSize(20).ExportSpriteSheet([]avatar.SpriteVariation{
		{Background: "#ff0000", Shape: avatar.Square},
		{Background: "#0000ff", Shape: avatar.Square},
	}, filepath.Join(dir, "s.png"), avatar.FormatPNG, avatar.ExportOptions{})
	if err != nil {
		t.Fatal(err)
	}

	if sheet.Bounds().Dx() != 40 || nrgba(sheet, 10, 10) != [4]uint8{255, 0, 0, 255} || nrgba(sheet, 30, 10) != [4]uint8{0, 0, 255, 255} {
		t.Error("sprite")
	}
}

func TestPlaceholderAndBlur(t *testing.T) {
	a := avatar.New(avatar.DefaultConfig()).Create("Ada Lovelace")

	uri, err := a.Placeholder(32, 32)
	if err != nil {
		t.Fatal(err)
	}

	img := decodeURI(t, uri)
	if img.Bounds().Dx() != 32 || nrgba(img, 0, 0)[3] >= 40 || a.Width() != 100 {
		t.Error("placeholder")
	}

	sq, _ := plain().Create("").WithShape(avatar.Square).WithBackground("#ff0000").WithSize(40).Render()
	blurred := avatar.Blur(sq, 3)

	if nrgba(blurred, 20, 20) != [4]uint8{255, 0, 0, 255} {
		t.Error("flat color kept")
	}

	if e := nrgba(blurred, 0, 20); e[3] == 0 || e[3] == 255 || e[0] != 255 {
		t.Errorf("edge %v", e)
	}
}

func TestSameNameSameAvatar(t *testing.T) {
	a := avatar.New(avatar.DefaultConfig()).Create("Joko Widodo")
	b := avatar.New(avatar.DefaultConfig()).Create("Joko Widodo")
	pa, _ := a.PNG()
	pb, _ := b.PNG()

	if a.Background() != b.Background() || !bytes.Equal(pa, pb) {
		t.Error("not deterministic")
	}
}

func TestThemesChangeThePalette(t *testing.T) {
	a := avatar.New(avatar.DefaultConfig()).Create("Joko Widodo")
	g := a.WithTheme("grayscale-dark")

	ok := false
	for _, c := range []string{"#2d3748", "#4a5568", "#718096"} {
		ok = ok || g.Background() == c
	}

	if !ok || g.Foreground() != "#e2e8f0" || a.WithTheme("pastel").Foreground() != "#FFF" {
		t.Error("themes")
	}
}

func TestParseColor(t *testing.T) {
	for in, want := range map[string]avatar.Color{
		"#fff": avatar.White, "#F44336": avatar.RGB(0xf4, 0x43, 0x36), "#11223344": avatar.RGBA(0x11, 0x22, 0x33, 0x44),
		"rgb(1, 2, 3)": avatar.RGB(1, 2, 3), "rgba(1,2,3,0.5)": avatar.RGBA(1, 2, 3, 128), "Transparent": avatar.Transparent,
	} {
		if got, err := avatar.ParseColor(in); err != nil || got != want {
			t.Errorf("%q: %v %v", in, got, err)
		}
	}

	for _, in := range []string{"", "#12", "#gggggg", "rgb(1,2)", "rgba(1,2,3,2)", "notacolor"} {
		if _, err := avatar.ParseColor(in); err == nil {
			t.Errorf("%q should fail", in)
		}
	}
}

func TestShapeParsing(t *testing.T) {
	if s, err := avatar.ParseShape("Square"); err != nil || s != avatar.Square {
		t.Error(s, err)
	}

	if _, err := avatar.ParseShape("hexagon"); !errors.Is(err, avatar.ErrUnsupportedShape) {
		t.Error(err)
	}
}
