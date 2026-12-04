package captcha_test

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/png"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	_ "image/jpeg"

	"github.com/ozkanozcan/ozsuite-go/captcha"
)

func newImageCaptcha(t *testing.T, opts ...captcha.ImageOption) *captcha.ImageCaptcha {
	t.Helper()
	c, err := captcha.NewImageCaptcha(opts...)
	if err != nil {
		t.Fatal(err)
	}

	return c
}

func TestEveryBuiltinPresetRendersAJPEGOfItsSize(t *testing.T) {
	c := newImageCaptcha(t)
	for name, size := range map[string][2]int{"default": {345, 65}, "flat": {345, 65}, "mini": {60, 32}, "inverse": {120, 36}, "math": {120, 36}} {
		g, err := c.Generate(name)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		img, format, err := image.Decode(bytes.NewReader(g.Image))
		if err != nil || format != "jpeg" {
			t.Fatalf("%s: decode = %v, %v", name, format, err)
		}
		if b := img.Bounds(); b.Dx() != size[0] || b.Dy() != size[1] {
			t.Errorf("%s: size = %v", name, b)
		}
		if g.MIME() != "image/jpeg" || g.ExpiresIn != 60*time.Second {
			t.Errorf("%s: mime %q expires %v", name, g.MIME(), g.ExpiresIn)
		}
	}
}

func TestPNGOutput(t *testing.T) {
	o := captcha.PresetMini()
	o.Format = captcha.FormatPNG
	c := newImageCaptcha(t, captcha.WithPreset("png", o))
	g, err := c.Generate("png")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := png.Decode(bytes.NewReader(g.Image)); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(g.DataURI(), "data:image/png;base64,") || g.Format.Extension() != "png" {
		t.Errorf("data uri %.30s", g.DataURI())
	}
}

func TestTextFollowsThePreset(t *testing.T) {
	c := newImageCaptcha(t)
	g, _ := c.Generate("default")
	if len(g.Solution()) != 6 || g.Solution() != strings.ToLower(g.Solution()) {
		t.Errorf("default solution %q", g.Solution())
	}
	m, _ := c.Generate("mini")
	if len(m.Solution()) != 3 {
		t.Errorf("mini solution %q", m.Solution())
	}
	upper := false
	for range 60 {
		s, _ := c.Generate("inverse")
		if strings.ToLower(s.Solution()) != s.Solution() {
			upper = true
		}
	}
	if !upper {
		t.Error("the case sensitive preset never produced an upper case letter")
	}
}

func TestMathPresetExpectsTheSum(t *testing.T) {
	c := newImageCaptcha(t)
	for range 30 {
		g, _ := c.Generate("math")
		n, err := strconv.Atoi(g.Solution())
		if err != nil || n < 11 || n > 39 || !g.Answer.Verify(g.Solution()) {
			t.Fatalf("math solution %q", g.Solution())
		}
	}
}

func TestSeededGeneratorIsReproducible(t *testing.T) {
	c := newImageCaptcha(t)
	draw := func(seed uint64) *captcha.Generated {
		g, err := c.GenerateWith(rand.New(rand.NewPCG(seed, 7)), "default")
		if err != nil {
			t.Fatal(err)
		}

		return g
	}
	a, b, other := draw(1), draw(1), draw(2)
	if a.Solution() != b.Solution() || !bytes.Equal(a.Image, b.Image) {
		t.Error("the same seed gave different output")
	}
	if bytes.Equal(a.Image, other.Image) {
		t.Error("different seeds gave the same image")
	}
}

func TestCustomCharactersLengthAndFixedAnswers(t *testing.T) {
	digits := captcha.DefaultImageOptions()
	digits.Characters, digits.Length = []rune("7"), 4
	fixed := captcha.DefaultImageOptions()
	fixed.FixedAnswer, fixed.Sensitive = "Abc12", true
	c := newImageCaptcha(t, captcha.WithPreset("digits", digits), captcha.WithPreset("fixed", fixed))

	if g, _ := c.Generate("digits"); g.Solution() != "7777" {
		t.Errorf("digits %q", g.Solution())
	}
	g, _ := c.Generate("fixed")
	if g.Solution() != "Abc12" || !g.Answer.Verify("Abc12") || g.Answer.Verify("abc12") {
		t.Error("fixed answer handling")
	}

	all := newImageCaptcha(t, captcha.WithCharacters("x"))
	if g, _ := all.Generate("mini"); g.Solution() != "xxx" {
		t.Errorf("global characters %q", g.Solution())
	}
}

func TestAnswersAreSaltedCaseAwareAndHidden(t *testing.T) {
	ins, sens := captcha.NewAnswer("AbC", false), captcha.NewAnswer("AbC", true)
	if !ins.Verify("abc") || !ins.Verify("  ABC ") || ins.Verify("abd") {
		t.Error("insensitive answer")
	}
	if !sens.Verify("AbC") || sens.Verify("abc") || sens.Verify("") {
		t.Error("sensitive answer")
	}
	if captcha.NewAnswer("same", false).Hash == captcha.NewAnswer("same", false).Hash {
		t.Error("two answers share a digest, the salt is not random")
	}
	if strings.Contains(sens.String()+sens.GoString(), sens.Hash) {
		t.Error("the digest is printed")
	}
	if (captcha.Answer{}).Verify("") {
		t.Error("an empty answer verifies")
	}
}

func TestGeneratedStringHidesTheSolution(t *testing.T) {
	o := captcha.DefaultImageOptions()
	o.FixedAnswer = "SeCrEt9"
	g, _ := newImageCaptcha(t, captcha.WithPreset("f", o)).Generate("f")
	if strings.Contains(strings.ToLower(g.String()), "secret9") {
		t.Error("the solution is printed")
	}
}

func TestMemoryStoreChecksOnceAndExpires(t *testing.T) {
	o := captcha.DefaultImageOptions()
	o.FixedAnswer = "k3y"
	short := o
	short.Expire = time.Millisecond
	c := newImageCaptcha(t, captcha.WithPreset("fixed", o), captcha.WithPreset("short", short))
	s := captcha.NewMemoryStore()

	issued, err := s.Issue(c, "fixed")
	if err != nil || len(issued.Key) != 40 || issued.Sensitive || !strings.HasPrefix(issued.DataURI(), "data:image/jpeg;base64,") {
		t.Fatalf("issued = %+v, %v", issued.Key, err)
	}
	if !s.Check(issued.Key, "K3Y") || s.Check(issued.Key, "k3y") {
		t.Error("a key must work exactly once")
	}
	second, _ := s.Issue(c, "fixed")
	if s.Check(second.Key, "nope") || s.Check(second.Key, "k3y") || s.Check("unknown", "k3y") {
		t.Error("a wrong attempt must consume the key")
	}

	e, _ := s.Issue(c, "short")
	time.Sleep(10 * time.Millisecond)
	if s.Check(e.Key, "k3y") {
		t.Error("an expired key passed")
	}
	s.Issue(c, "short")
	time.Sleep(10 * time.Millisecond)
	s.Issue(c, "short")
	if s.Len() != 1 {
		t.Errorf("expired entries kept: %d", s.Len())
	}
}

func TestImageErrorsAreTyped(t *testing.T) {
	c := newImageCaptcha(t)
	if _, err := c.Generate("nope"); !errors.Is(err, captcha.ErrUnknownPreset) {
		t.Errorf("unknown preset: %v", err)
	}
	empty := captcha.DefaultImageOptions()
	empty.Characters = nil
	huge := captcha.DefaultImageOptions()
	huge.Width = 10000
	zero := captcha.DefaultImageOptions()
	zero.Height = 0
	c2 := newImageCaptcha(t, captcha.WithPreset("empty", empty), captcha.WithPreset("huge", huge), captcha.WithPreset("zero", zero))
	if _, err := c2.Generate("empty"); !errors.Is(err, captcha.ErrNoCharacters) {
		t.Errorf("empty: %v", err)
	}
	for _, name := range []string{"huge", "zero"} {
		if _, err := c2.Generate(name); !errors.Is(err, captcha.ErrImageSize) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestParseColor(t *testing.T) {
	for in, want := range map[string]color.RGBA{
		"#28faef": {0x28, 0xfa, 0xef, 255}, "ff00ff": {255, 0, 255, 255}, "#f0a": {255, 0, 170, 255},
	} {
		if got, err := captcha.ParseColor(in); err != nil || got != want {
			t.Errorf("%s = %v, %v", in, got, err)
		}
	}
	for _, bad := range []string{"blue", "#12345", "#+12345", "#12é456", ""} {
		if _, err := captcha.ParseColor(bad); err == nil {
			t.Errorf("%q parsed", bad)
		}
	}
}

func TestFontsAndBackgroundsFromDirectories(t *testing.T) {
	fonts, bgs := t.TempDir(), t.TempDir()
	data, err := os.ReadFile("fonts/Asap-Bold.ttf")
	if err != nil {
		t.Fatal(err)
	}
	must(t, os.WriteFile(filepath.Join(fonts, "only.ttf"), data, 0o600))
	must(t, os.WriteFile(filepath.Join(fonts, "notes.txt"), []byte("x"), 0o600))
	green := image.NewRGBA(image.Rect(0, 0, 40, 20))
	for i := 0; i < len(green.Pix); i += 4 {
		green.Pix[i], green.Pix[i+1], green.Pix[i+2], green.Pix[i+3] = 10, 200, 10, 255
	}
	var buf bytes.Buffer
	must(t, png.Encode(&buf, green))
	must(t, os.WriteFile(filepath.Join(bgs, "green.png"), buf.Bytes(), 0o600))

	plain := captcha.DefaultImageOptions()
	plain.Lines, plain.Format, plain.FixedAnswer = 0, captcha.FormatPNG, "."
	c := newImageCaptcha(t, captcha.WithFontsDir(fonts), captcha.WithBackgroundsDir(bgs), captcha.WithPreset("plain", plain))
	g, err := c.Generate("plain")
	if err != nil {
		t.Fatal(err)
	}
	img, _ := png.Decode(bytes.NewReader(g.Image))
	if r, gr, b, _ := img.At(2, 2).RGBA(); r>>8 != 10 || gr>>8 != 200 || b>>8 != 10 {
		t.Errorf("pixel = %d %d %d", r>>8, gr>>8, b>>8)
	}
}

func TestBadDirectoriesAreReported(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "nope")
	if _, err := captcha.NewImageCaptcha(captcha.WithFontsDir(missing)); err == nil {
		t.Error("missing fonts dir accepted")
	}
	if _, err := captcha.NewImageCaptcha(captcha.WithBackgroundsDir(missing)); err == nil {
		t.Error("missing backgrounds dir accepted")
	}
	empty := t.TempDir()
	if _, err := captcha.NewImageCaptcha(captcha.WithFontsDir(empty)); !errors.Is(err, captcha.ErrNoFonts) {
		t.Errorf("empty fonts dir: %v", err)
	}
	must(t, os.WriteFile(filepath.Join(empty, "broken.png"), []byte("not a png"), 0o600))
	if _, err := captcha.NewImageCaptcha(captcha.WithBackgroundsDir(empty)); err == nil {
		t.Error("broken background accepted")
	}
	if _, err := captcha.NewImageCaptcha(captcha.WithFont([]byte("nope"))); !errors.Is(err, captcha.ErrNoFonts) {
		t.Errorf("bad font: %v", err)
	}
}

func TestImgTagEscapesAndIgnoresSrc(t *testing.T) {
	got := captcha.ImgTag("https://e.com/captcha/flat?abc", map[string]string{"class": `captcha "big"`, "src": "evil", "alt": "<x>", "on click": "x"})
	want := `<img src="https://e.com/captcha/flat?abc" alt="&lt;x&gt;" class="captcha &#34;big&#34;">`
	if got != want {
		t.Errorf("tag = %s", got)
	}
}

func TestCacheBusterKeepsAQuery(t *testing.T) {
	a, b := captcha.WithCacheBuster("/captcha/default"), captcha.WithCacheBuster("/captcha/default?x=1")
	if !strings.HasPrefix(a, "/captcha/default?") || len(a) != len("/captcha/default?")+8 || !strings.HasPrefix(b, "/captcha/default?x=1&") {
		t.Errorf("%s %s", a, b)
	}
	if captcha.WithCacheBuster("/a") == captcha.WithCacheBuster("/a") {
		t.Error("the buster repeats")
	}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
