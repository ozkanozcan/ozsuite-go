package avatar_test

import (
	"bytes"
	"errors"
	"image/png"
	"strings"
	"testing"
	"testing/fstest"

	laravel "go.laravel.com"
	"go.laravel.com/cache"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/ozkanozcan/ozsuite-go/laravelgo/avatar"
)

const viewTemplate = `<div id="inline">{{avatar .Name "size" 48 "shape" "square" "background" "#112233"}}</div>
<img id="uri" src="{{avatarURI "Citra" "theme" "grayscale-dark"}}" alt="">
<img id="png" src="{{avatarBase64 "Citra" "size" 32}}" alt="">
<img id="gravatar" src="{{avatarGravatar "uyab@example.net" "size" 80 "d" "identicon"}}" alt="">`

type page struct{ Name string }

func newApp(t testing.TB, pkg *avatar.Package, with ...laraveltest.Option) *laraveltest.Client {
	t.Helper()

	return laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{pkg},
		Views: fstest.MapFS{
			"av.html":      {Data: []byte(viewTemplate)},
			"bad.html":     {Data: []byte(`{{avatar "x" "size"}}`)},
			"unknown.html": {Data: []byte(`{{avatar "x" "color" "red"}}`)},
			"shape.html":   {Data: []byte(`{{avatar "x" "shape" "hexagon"}}`)},
		},
		Routes: laravel.Routes{Web: func(route *routing.Router, _ *config.Config) {
			route.Get("/page", func(r *web.Request) *web.Response {
				return web.View("av", page{Name: "Bayu Hendra"})
			})
			route.Get("/view/{name}", func(r *web.Request) *web.Response {
				return web.View(r.PathValue("name"), nil)
			})
			route.Get("/svg", func(r *web.Request) *web.Response {
				return avatar.SVGResponse(avatar.Make(r, "Joko Widodo").WithSize(64))
			})
			route.Get("/png", func(r *web.Request) *web.Response {
				return avatar.PNGResponse(avatar.Make(r, "Joko Widodo").WithSize(64))
			})
			route.Get("/broken", func(r *web.Request) *web.Response {
				return avatar.PNGResponse(avatar.Make(r, "Joko").WithBackground("nope"))
			})
		}},
	}, with...)
}

func env(vars map[string]string) laraveltest.Option { return laraveltest.Env(vars) }

func TestDefaultsApplyWithoutAnyEnvironment(t *testing.T) {
	client := newApp(t, avatar.New())
	a := avatar.Make(client.Context(), "Bayu Hendra Winata")

	if a.Initials() != "BH" || a.Width() != 100 || a.Shape() != avatar.Circle || a.FontSize() != 48 {
		t.Errorf("defaults: %q %d %s %v", a.Initials(), a.Width(), a.Shape(), a.FontSize())
	}

	if cfg := a.Config(); len(cfg.Backgrounds) != 15 || len(cfg.Themes) != 4 || cfg.Theme[0] != "colorful" || !cfg.Cache.Active() {
		t.Errorf("config: %+v", cfg)
	}
}

func TestSettingsComeFromTheEnvironment(t *testing.T) {
	client := newApp(t, avatar.New(), env(map[string]string{
		"AVATAR_SHAPE": "square", "AVATAR_WIDTH": "64", "AVATAR_HEIGHT": "48", "AVATAR_CHARS": "3",
		"AVATAR_FONT_SIZE": "20.5", "AVATAR_UPPERCASE": "true", "AVATAR_BACKGROUNDS": "#111111, #222222",
		"AVATAR_FOREGROUNDS": "#eeeeee", "AVATAR_BORDER_SIZE": "3", "AVATAR_BORDER_COLOR": "foreground",
		"AVATAR_THEME": "pastel,grayscale-dark", "AVATAR_CACHE_DURATION": "0",
	}))

	cfg := avatar.From(client.Context()).Config()

	if cfg.Shape != avatar.Square || cfg.Width != 64 || cfg.Height != 48 || cfg.Chars != 3 || cfg.FontSize != 20.5 || !cfg.Uppercase {
		t.Errorf("config: %+v", cfg)
	}

	if strings.Join(cfg.Backgrounds, "|") != "#111111|#222222" || strings.Join(cfg.Foregrounds, "|") != "#eeeeee" ||
		cfg.Border.Size != 3 || cfg.Border.Color != avatar.BorderForeground ||
		strings.Join(cfg.Theme, "|") != "pastel|grayscale-dark" {
		t.Errorf("config: %+v", cfg)
	}

	if cfg.Cache.Active() {
		t.Error("a duration of 0 disables the cache")
	}
}

func TestConfigureFunctionsRunAfterTheEnvironment(t *testing.T) {
	client := newApp(t,
		avatar.New(func(c *avatar.Config) {
			c.Width = 64
			c.Themes = append(c.Themes, avatar.NamedTheme{Name: "brand", Theme: avatar.Palette([]string{"#0f766e"}, []string{"#ffffff"})})
			c.Theme = []string{"brand"}
		}),
		env(map[string]string{"AVATAR_WIDTH": "128"}),
	)

	a := avatar.Make(client.Context(), "Ada")
	if a.Width() != 64 || a.Background() != "#0f766e" {
		t.Errorf("got %d %s", a.Width(), a.Background())
	}
}

func TestInvalidSettingsStopTheApplication(t *testing.T) {
	tests := []struct {
		name string
		vars map[string]string
		want string
	}{
		{"bad shape", map[string]string{"AVATAR_SHAPE": "hexagon"}, "AVATAR_SHAPE"},
		{"width not a number", map[string]string{"AVATAR_WIDTH": "big"}, "AVATAR_WIDTH"},
		{"font size not a number", map[string]string{"AVATAR_FONT_SIZE": "huge"}, "AVATAR_FONT_SIZE"},
		{"zero width", map[string]string{"AVATAR_WIDTH": "0"}, "AVATAR_WIDTH"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := laravel.New(laravel.Options{
				Config:   laraveltest.Config(),
				Env:      config.NewEnv(tt.vars),
				Packages: []laravel.Package{avatar.New()},
			})
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("got %v, want an error mentioning %q", err, tt.want)
			}
		})
	}
}

func TestTemplateBeforeRegisterHasTheLibraryDefaults(t *testing.T) {
	if got := avatar.New().Template().Create("Joko Widodo").Initials(); got != "JW" {
		t.Error(got)
	}
}

func TestRegisterCanRunMoreThanOnce(t *testing.T) {
	pkg := avatar.New()

	for range 2 {
		client := newApp(t, pkg)
		if avatar.Make(client.Context(), "x").Initials() != "x" {
			t.Fatal("initials")
		}
	}
}

func TestFromPanicsWithoutThePackage(t *testing.T) {
	client := laraveltest.New(t, laravel.Options{})

	defer func() {
		if recover() == nil {
			t.Error("From should panic when the package is not installed")
		}
	}()

	avatar.From(client.Context())
}

func TestMakeReturnsIndependentAvatars(t *testing.T) {
	client := newApp(t, avatar.New())
	small := avatar.Make(client.Context(), "Ada").WithSize(32)

	if small.Width() != 32 || avatar.Make(client.Context(), "Ada").Width() != 100 {
		t.Error("changing one avatar must not change the defaults")
	}
}

func TestViewFunctions(t *testing.T) {
	client := newApp(t, avatar.New())
	res := client.Get("/page").AssertOK()

	for _, want := range []string{
		`<div id="inline"><svg xmlns="http://www.w3.org/2000/svg" width="48" height="48"`,
		`<rect `,
		`fill="#112233"`,
		`>BH</text>`,
		`<img id="uri" src="data:image/svg&#43;xml;base64,`,
		`<img id="png" src="data:image/png;base64,iVBORw0KGgo`,
		`<img id="gravatar" src="https://www.gravatar.com/avatar/0c5cbf5a8762d91d930795a6107b2ce5814a6ab26e60c7ec6b75bc81c7dfe3ee?d=identicon&amp;s=80"`,
	} {
		if !strings.Contains(res.Body, want) {
			t.Errorf("page lacks %q", want)
		}
	}

	for _, bad := range []string{"&lt;svg", "ZgotmplZ"} {
		if strings.Contains(res.Body, bad) {
			t.Errorf("page contains %q", bad)
		}
	}

}

func TestBadViewOptionsFailTheRender(t *testing.T) {
	client := newApp(t, avatar.New())

	for _, name := range []string{"bad", "unknown", "shape"} {
		client.Get("/view/" + name).AssertInternalServerError()
	}
}

func TestSVGResponse(t *testing.T) {
	client := newApp(t, avatar.New())
	res := client.Get("/svg").AssertOK().AssertHeader("Content-Type", "image/svg+xml").AssertHeader("Cache-Control", "public, max-age=86400")

	if !strings.HasPrefix(res.Body, "<svg ") || !strings.Contains(res.Body, `width="64"`) {
		t.Errorf("body: %.100s", res.Body)
	}
}

func TestPNGResponse(t *testing.T) {
	client := newApp(t, avatar.New())
	res := client.Get("/png").AssertOK().AssertHeader("Content-Type", "image/png")

	img, err := png.Decode(bytes.NewReader([]byte(res.Body)))
	if err != nil || img.Bounds().Dx() != 64 {
		t.Fatalf("not a 64 pixel PNG: %v", err)
	}
}

func TestResponseFailuresBecomeErrorResponses(t *testing.T) {
	newApp(t, avatar.New()).Get("/broken").AssertInternalServerError()
}

func TestBase64GoesThroughTheFrameworkCache(t *testing.T) {
	client := newApp(t, avatar.New())
	ctx := client.Context()
	a := avatar.Make(ctx, "Citra")

	first, err := avatar.Base64(ctx, a)
	if err != nil || !strings.HasPrefix(first, "data:image/png;base64,") {
		t.Fatal(first, err)
	}

	cached, ok, err := cache.Get[string](ctx, a.CacheKey())
	if err != nil || !ok || cached != first {
		t.Fatalf("not in the framework cache: %v %v", ok, err)
	}

	if again, _ := avatar.Base64(ctx, a); again != first {
		t.Error("second call differs")
	}
}

func TestBase64SkipsTheCacheWhenDisabled(t *testing.T) {
	client := newApp(t, avatar.New(), env(map[string]string{"AVATAR_CACHE_ENABLED": "false"}))
	ctx := client.Context()
	a := avatar.Make(ctx, "Citra")

	if _, err := avatar.Base64(ctx, a); err != nil {
		t.Fatal(err)
	}

	if _, ok, _ := cache.Get[string](ctx, a.CacheKey()); ok {
		t.Error("written to the cache")
	}
}

func TestReexports(t *testing.T) {
	a := avatar.NewAvatar(avatar.MinimalConfig()).Create("Ada Lovelace").WithShape(avatar.Square)

	if a.Initials() != "AL" || len(avatar.BuiltinThemes()) != 4 || !avatar.EmbeddedFont().IsEmbedded() {
		t.Error("reexports")
	}

	if _, err := avatar.ParseColor("nope"); !errors.Is(err, avatar.ErrInvalidColor) {
		t.Error(err)
	}
}
