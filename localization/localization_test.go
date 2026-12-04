package localization

import (
	"errors"
	"reflect"
	"testing"
	"testing/fstest"
)

func TestNewValidation(t *testing.T) {
	en, _ := Known("en")
	for name, tt := range map[string]struct {
		cfg  Config
		want error
	}{
		"no locales":      {Config{DefaultLocale: "en"}, ErrNoSupportedLocales},
		"default missing": {Config{DefaultLocale: "tr", Locales: []Locale{en}}, ErrUnsupportedLocale},
		"duplicate":       {Config{DefaultLocale: "en", Locales: []Locale{en, en}}, ErrInvalidConfig},
		"bad code":        {Config{DefaultLocale: "a/b", Locales: []Locale{{Code: "a/b"}}}, ErrInvalidConfig},
		"order unknown":   {Config{DefaultLocale: "en", Locales: []Locale{en}, Order: []string{"xx"}}, ErrInvalidConfig},
		"mapping clash":   {Config{DefaultLocale: "en", Locales: []Locale{en, {Code: "es"}}, Mapping: map[string]string{"en": "es"}}, ErrInvalidConfig},
		"mapping shared":  {Config{DefaultLocale: "en", Locales: []Locale{en, {Code: "es"}}, Mapping: map[string]string{"en": "x", "es": "x"}}, ErrInvalidConfig},
		"alias to none":   {Config{DefaultLocale: "en", Locales: []Locale{en}, Mapping: map[string]string{"a": "b"}}, ErrInvalidConfig},
	} {
		if _, err := New(tt.cfg); !errors.Is(err, tt.want) {
			t.Errorf("%s: err = %v, want %v", name, err, tt.want)
		}
	}
}

func TestLocaleAccessors(t *testing.T) {
	l := newLoc(t, false, func(c *Config) { c.Order = []string{"es"} })
	if l.Default() != "en" || !reflect.DeepEqual(l.Codes(), []string{"en", "es"}) {
		t.Fatal(l.Codes())
	}
	if got := l.Ordered(); got[0].Code != "es" || got[1].Code != "en" {
		t.Errorf("ordered = %v", got)
	}
	en, _ := l.Locale("en")
	if en.Name != "English" || en.Regional != "en_GB" || en.Native != "English" || en.Script != "Latn" || en.Direction() != "ltr" {
		t.Errorf("en = %+v", en)
	}
	es, _ := l.Locale("es")
	if es.Name != "Spanish" || es.Regional != "es_ES" || es.Native != "español" {
		t.Errorf("es = %+v", es)
	}
	ar, _ := Known("ar")
	if ar.Direction() != "rtl" || (Locale{Dir: "rtl"}).Direction() != "rtl" || (Locale{Script: "Latn"}).Direction() != "ltr" {
		t.Error("direction")
	}
	if len(KnownCodes()) < 290 {
		t.Errorf("known table has %d locales", len(KnownCodes()))
	}
	if _, ok := l.Locale("de"); ok {
		t.Error("de is not supported")
	}
}

func TestMappingAndSupport(t *testing.T) {
	l := newLoc(t, false, func(c *Config) { c.Mapping = map[string]string{"en": "custom"} })
	if !l.IsSupported("en") || !l.IsSupported("custom") || l.IsSupported("") || l.IsSupported("de") {
		t.Error("IsSupported")
	}
	if l.URLCode("en") != "custom" || l.URLCode("es") != "es" || l.FromURLCode("custom") != "en" || l.FromURLCode("zz") != "zz" {
		t.Error("mapping")
	}
	if loc, ok := l.Resolve("custom"); !ok || loc != "en" {
		t.Error("Resolve custom")
	}
	if _, ok := l.Resolve("en"); ok {
		t.Error("the plain code of a mapped locale is not a URL segment")
	}
	c := Context{Locale: "en", Root: testRoot}
	for _, loc := range []string{"en", "custom"} {
		got, err := l.LocalizedURL(c, loc, "some-route")
		if err != nil || got != "http://localhost/custom/some-route" {
			t.Errorf("LocalizedURL(%s) = %q, %v", loc, got, err)
		}
	}
	if got, _ := l.LocalizedURL(c, "en", "http://localhost/custom"); got != "http://localhost/custom" {
		t.Errorf("got %q", got)
	}
}

func TestPrefixAndHidden(t *testing.T) {
	l := newLoc(t, true)
	if l.Prefix("en") != "" || l.Prefix("es") != "es" || !l.IsHiddenDefault("en") || l.IsHiddenDefault("es") {
		t.Error("hidden default")
	}
	l = newLoc(t, false)
	if l.Prefix("en") != "en" || l.IsHiddenDefault("en") {
		t.Error("visible default")
	}
	if !newLoc(t, true).HideURLAndAcceptHeader() || newLoc(t, true, func(c *Config) { c.UseAcceptLanguageHeader = false }).HideURLAndAcceptHeader() {
		t.Error("HideURLAndAcceptHeader")
	}
}

func TestIgnored(t *testing.T) {
	l := newLoc(t, false, func(c *Config) { c.URLsIgnored = []string{"/skipped", "/api/*", "/"} })
	for _, tt := range []struct {
		method, path string
		want         bool
	}{
		{"GET", "/skipped", true},
		{"GET", "/skipped/", true},
		{"GET", "/skipped/more", false},
		{"GET", "/api/v1/users", true},
		{"GET", "/", true},
		{"GET", "/about", false},
		{"POST", "/about", true},
		{"delete", "/about", true},
		{"GET", "/apix", false},
	} {
		if got := l.Ignored(tt.method, tt.path); got != tt.want {
			t.Errorf("Ignored(%s %s) = %v", tt.method, tt.path, got)
		}
	}
}

func TestCurrent(t *testing.T) {
	l := newLoc(t, false)
	if l.Current(Context{Locale: "es"}) != "es" {
		t.Error("set locale wins")
	}
	if l.Current(Context{AcceptLanguage: "es-ES,es;q=0.9"}) != "es" {
		t.Error("negotiated")
	}
	if l.Current(Context{}) != "en" {
		t.Error("default")
	}
	off := newLoc(t, false, func(c *Config) { c.UseAcceptLanguageHeader = false })
	if off.Current(Context{AcceptLanguage: "es"}) != "en" {
		t.Error("header ignored when disabled")
	}
}

func TestLoadJSON(t *testing.T) {
	fsys := fstest.MapFS{
		"lang/es/routes.json": {Data: []byte(`{"about":"acerca","nested":{"deep":"x"}}`)},
		"lang/en/routes.json": {Data: []byte(`{"about":"about"}`)},
		"lang/fr/bad.json":    {Data: []byte(`{`)},
	}
	tr, err := LoadJSON(fsys, "lang", []string{"en", "es", "de"})
	if err != nil {
		t.Fatal(err)
	}
	if tr.Get("routes.about", "es") != "acerca" || tr.Get("routes.nested.deep", "es") != "x" || !tr.Has("routes.about", "en") {
		t.Errorf("%v", tr)
	}
	if tr.Get("routes.zz", "es") != "routes.zz" || tr.Has("routes.about", "de") {
		t.Error("missing keys")
	}
	if _, err := LoadJSON(fsys, "lang", []string{"fr"}); err == nil {
		t.Error("bad json must fail")
	}
}

func TestTransRegistersOnce(t *testing.T) {
	l, _ := New(Config{DefaultLocale: "en", Locales: []Locale{{Code: "en"}}}, WithTranslator(testTranslator))
	if l.Trans("routes.about", "es") != "acerca" {
		t.Error("translation")
	}
	l.Trans("routes.about", "en")
	if got := l.TranslatedRoutes(); !reflect.DeepEqual(got, []string{"routes.about"}) {
		t.Errorf("routes = %v", got)
	}
	bare, _ := New(Config{DefaultLocale: "en", Locales: []Locale{{Code: "en"}}})
	if bare.Trans("k", "en") != "k" {
		t.Error("without translator the key comes back")
	}
}
