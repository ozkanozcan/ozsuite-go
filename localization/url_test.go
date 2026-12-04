package localization

import (
	"reflect"
	"testing"
)

type row struct{ in, want string }

// Vectors of the PHP package's getLocalizedURL data provider (hide default x force).
func TestLocalizedURLFormat(t *testing.T) {
	const r = testRoot + "/"
	esPaths := []row{
		{"", "es"}, {"es", "es"}, {"en/about", "es/acerca"}, {"ver/1", "es/ver/1"},
		{"view/1/project", "es/ver/1/proyecto"}, {"view/1/project/1", "es/ver/1/proyecto/1"},
		{"en/view/1/project/1", "es/ver/1/proyecto/1"}, {"manage/1", "es/administrar/1"},
		{"manage", "es/administrar"}, {"manage/", "es/administrar"}, {"manage/0", "es/administrar/0"},
		{"manage/0?ex=2&ex2=a", "es/administrar/0?ex=2&ex2=a"},
	}
	enShown := []row{
		{"en", "en"}, {"about", "en/about"}, {"ver/1", "en/ver/1"}, {"view/1/project", "en/view/1/project"},
		{"view/1/project/1", "en/view/1/project/1"}, {"en/view/1/project/1", "en/view/1/project/1"},
		{"manage/1", "en/manage/1"}, {"manage", "en/manage"}, {"manage/", "en/manage"}, {"manage/0", "en/manage/0"},
		{"manage/0?ex=2&ex2=a", "en/manage/0?ex=2&ex2=a"},
	}
	enHidden := []row{
		{"en", ""}, {"about", "about"}, {"ver/1", "ver/1"}, {"view/1/project", "view/1/project"},
		{"view/1/project/1", "view/1/project/1"}, {"en/view/1/project/1", "view/1/project/1"},
		{"manage/1", "manage/1"}, {"manage", "manage"}, {"manage/", "manage"}, {"manage/0", "manage/0"},
		{"manage/0?ex=2&ex2=a", "manage/0?ex=2&ex2=a"},
	}
	for _, hide := range []bool{false, true} {
		for _, force := range []bool{false, true} {
			l := newLoc(t, hide)
			var opts []URLOption
			if force {
				opts = append(opts, ForceLocale())
			}
			check := func(locale string, rows []row) {
				for _, rw := range rows {
					got, err := l.LocalizedURL(ctx(), locale, r+rw.in, opts...)
					if err != nil || got != r+rw.want {
						t.Errorf("hide=%v force=%v %s %q = %q (%v), want %q", hide, force, locale, rw.in, got, err, r+rw.want)
					}
				}
			}
			check("es", esPaths)
			if hide && !force {
				check("en", enHidden)
			} else {
				check("en", enShown)
			}
		}
	}
}

func TestLocalizedURLCurrentPage(t *testing.T) {
	l := newLoc(t, false)
	c := Context{Locale: "en", Root: testRoot, URL: "http://localhost/en/about?q=2"}
	if got, _ := l.LocalizedURL(c, "en", ""); got != "http://localhost/en/about?q=2" {
		t.Errorf("not translated: %q", got)
	}
	c.RouteKey = "routes.about"
	if got, _ := l.LocalizedURL(c, "es", ""); got != "http://localhost/es/acerca?q=2" {
		t.Errorf("translated: %q", got)
	}
	if got, _ := l.LocalizedURL(Context{Root: testRoot, URL: "http://localhost/"}, "es", ""); got != "http://localhost/es" {
		t.Errorf("root: %q", got)
	}
	h := newLoc(t, true)
	c = Context{Locale: "en", Root: testRoot, URL: "http://localhost/en/about?q=2"}
	if got, _ := h.LocalizedURL(c, "en", ""); got != "http://localhost/about?q=2" {
		t.Errorf("hidden: %q", got)
	}
	// The fragment stays and the query comes before it.
	if got, _ := l.LocalizedURL(Context{Root: testRoot}, "es", "http://localhost/x?a=1#top"); got != "http://localhost/es/x?a=1#top" {
		t.Errorf("fragment: %q", got)
	}
}

func TestLocalizedURLRelativeAndBasePath(t *testing.T) {
	l := newLoc(t, false)
	if got, _ := l.LocalizedURL(Context{}, "es", "/page"); got != "/es/page" {
		t.Errorf("relative: %q", got)
	}
	if got, _ := l.LocalizedURL(Context{}, "es", "page"); got != "/es/page" {
		t.Errorf("no slash: %q", got)
	}
	c := Context{Root: testRoot, BasePath: "/app"}
	if got, _ := l.LocalizedURL(c, "es", "/page"); got != "http://localhost/app/es/page" {
		t.Errorf("base path: %q", got)
	}
	if got, _ := l.LocalizedURL(c, "es", "http://localhost/app/en/page"); got != "http://localhost/app/es/page" {
		t.Errorf("base path absolute: %q", got)
	}
	if got := l.NonLocalizedURL(c, "http://localhost/app/es/page"); got != "http://localhost/app/page" {
		t.Errorf("non-localized with base: %q", got)
	}
}

func TestLocalizedURLUnsupported(t *testing.T) {
	l := newLoc(t, false)
	if _, err := l.LocalizedURL(ctx(), "de", "/x"); err == nil {
		t.Fatal("expected an error")
	}
	if _, err := l.LocalizedURL(ctx(), "", "/x"); err == nil {
		t.Fatal("empty locale must fail")
	}
}

func TestNonLocalizedURL(t *testing.T) {
	l := newLoc(t, false)
	for in, want := range map[string]string{
		"http://localhost/en":        "http://localhost/",
		"http://localhost/es":        "http://localhost/",
		"http://localhost/en/view/1": "http://localhost/view/1",
		"http://localhost/es/ver/1":  "http://localhost/ver/1",
		"http://localhost/about?a=1": "http://localhost/about?a=1",
		"http://localhost/english":   "http://localhost/english",
	} {
		if got := l.NonLocalizedURL(ctx(), in); got != want {
			t.Errorf("NonLocalizedURL(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestRouteURL(t *testing.T) {
	l := newLoc(t, false)
	for _, tt := range []struct {
		locale, key string
		attrs       map[string]any
		want        string
	}{
		{"es", "routes.about", nil, "http://localhost/es/acerca"},
		{"en", "routes.about", nil, "http://localhost/en/about"},
		{"en", "routes.view", map[string]any{"id": 1}, "http://localhost/en/view/1"},
		{"es", "routes.view", map[string]any{"id": 1}, "http://localhost/es/ver/1"},
		{"es", "routes.view_project", map[string]any{"id": 1}, "http://localhost/es/ver/1/proyecto"},
		{"es", "routes.view_project", map[string]any{"id": "a b", "project_id": 2}, "http://localhost/es/ver/a%20b/proyecto/2"},
		{"es", "routes.manage", map[string]any{"file_id": nil}, "http://localhost/es/administrar"},
	} {
		got, ok := l.RouteURL(ctx(), tt.locale, tt.key, tt.attrs, false)
		if !ok || got != tt.want {
			t.Errorf("RouteURL(%s,%s) = %q %v, want %q", tt.locale, tt.key, got, ok, tt.want)
		}
	}
	h := newLoc(t, true)
	if got, _ := h.RouteURL(ctx(), "en", "routes.view", map[string]any{"id": 1}, false); got != "http://localhost/view/1" {
		t.Errorf("hidden: %q", got)
	}
	if got, _ := h.RouteURL(ctx(), "en", "routes.view", map[string]any{"id": 1}, true); got != "http://localhost/en/view/1" {
		t.Errorf("hidden forced: %q", got)
	}
	if _, ok := h.RouteURL(ctx(), "en", "routes.unknown", nil, false); ok {
		t.Error("nothing to build for an untranslated key under a hidden default")
	}
	if got, ok := l.RouteURL(ctx(), "es", "routes.unknown", nil, false); !ok || got != "http://localhost/es" {
		t.Errorf("untranslated: %q", got)
	}
}

type model struct{ slug map[string]string }

func (m model) LocalizedRouteKey(locale string) string { return m.slug[locale] }

type keyed struct{}

func (keyed) RouteKey() string { return "k1" }

func TestRoutableAttributes(t *testing.T) {
	l := newLoc(t, false)
	m := model{slug: map[string]string{"en": "company", "es": "empresa"}}
	if got, _ := l.RouteURL(ctx(), "en", "routes.view", map[string]any{"id": m}, false); got != "http://localhost/en/view/company" {
		t.Errorf("en: %q", got)
	}
	if got, _ := l.RouteURL(ctx(), "es", "routes.view", map[string]any{"id": m}, false); got != "http://localhost/es/ver/empresa" {
		t.Errorf("es: %q", got)
	}
	if got, _ := l.RouteURL(ctx(), "es", "routes.view", map[string]any{"id": keyed{}}, false); got != "http://localhost/es/ver/k1" {
		t.Errorf("keyed: %q", got)
	}
	// With explicit attributes a current page of a routable is translated.
	c := Context{Locale: "en", Root: testRoot, URL: "http://localhost/en/view/company", RouteKey: "routes.view", Attributes: map[string]any{"id": m}}
	if got, _ := l.LocalizedURL(c, "es", ""); got != "http://localhost/es/ver/empresa" {
		t.Errorf("current: %q", got)
	}
}

func TestAttributeHook(t *testing.T) {
	hook := func(locale string, attrs map[string]any) map[string]any {
		if locale == "es" && attrs["id"] == "company" {
			return map[string]any{"id": "empresa"}
		}
		return nil
	}
	l, err := New(newLoc(t, false).Config(), WithTranslator(testTranslator), WithAttributeHook(hook))
	if err != nil {
		t.Fatal(err)
	}
	l.Trans("routes.view", "en")
	c := Context{Locale: "en", Root: testRoot, URL: "http://localhost/en/view/company", RouteKey: "routes.view", Attributes: map[string]any{"id": "company"}}
	if got, _ := l.LocalizedURL(c, "es", ""); got != "http://localhost/es/ver/empresa" {
		t.Errorf("hook: %q", got)
	}
	if got, _ := l.LocalizedURL(c, "en", ""); got != "http://localhost/en/view/company" {
		t.Errorf("hook not for en: %q", got)
	}
}

func TestRouteKeyFromPath(t *testing.T) {
	l := newLoc(t, false)
	for in, want := range map[string]string{
		"http://localhost/":                    "",
		"http://localhost/es":                  "",
		"http://localhost/en/about":            "routes.about",
		"http://localhost/ver/1":               "",
		"http://localhost/view/1":              "routes.view",
		"http://localhost/view/1/project":      "routes.view_project",
		"http://localhost/view/1/project/1":    "routes.view_project",
		"http://localhost/en/view/1/project/1": "routes.view_project",
		"http://localhost/manage/1":            "routes.manage",
		"http://localhost/manage":              "routes.manage",
		"http://localhost/manage/":             "routes.manage",
		"http://localhost/manage/0":            "routes.manage",
		"http://localhost/manage/0?ex=2&ex2=a": "routes.manage",
	} {
		got, ok := l.RouteKeyFromPath(ctx(), in)
		if got != want || ok != (want != "") {
			t.Errorf("RouteKeyFromPath(%q) = %q %v, want %q", in, got, ok, want)
		}
	}
}

func TestAttributesFromPatterns(t *testing.T) {
	l := newLoc(t, false)
	c := ctx()
	for _, tt := range []struct {
		url  string
		want map[string]any
	}{
		{"http://localhost/view/1", map[string]any{"id": "1"}},
		{"http://localhost/en/view/1/project", map[string]any{"id": "1", "project_id": nil}},
		{"http://localhost/view/a%20b/project/3", map[string]any{"id": "a b", "project_id": "3"}},
		{"http://localhost/manage", map[string]any{"file_id": nil}},
		{"http://localhost/manage/0", map[string]any{"file_id": "0"}},
		{"http://localhost/nothing/here", map[string]any{}},
		{"http://localhost/view/1/extra/x/y", map[string]any{}},
	} {
		if got := l.Attributes(c, tt.url); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("Attributes(%q) = %#v, want %#v", tt.url, got, tt.want)
		}
	}
}

func TestAlternates(t *testing.T) {
	l := newLoc(t, true, func(c *Config) { c.Order = []string{"es", "en"} })
	c := Context{Locale: "en", Root: testRoot, URL: "http://localhost/page?x=1", Patterns: testPatterns}
	got := l.Alternates(c)
	if len(got) != 2 || got[0].Locale.Code != "es" || got[0].URL != "http://localhost/es/page?x=1" || got[0].Current ||
		got[1].Locale.Code != "en" || got[1].URL != "http://localhost/page?x=1" || !got[1].Current {
		t.Errorf("alternates = %+v", got)
	}
}
