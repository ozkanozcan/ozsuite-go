package localization

import "testing"

func TestFilterRedirect(t *testing.T) {
	hidden := newLoc(t, true, func(c *Config) { c.URLsIgnored = []string{"/skipped"} })
	c := Context{Locale: "en", Root: testRoot, URL: "http://localhost/en/test?a=1"}
	if got, ok := hidden.FilterRedirect(c, "GET", "/en/test"); !ok || got != "http://localhost/test?a=1" {
		t.Errorf("hidden default prefix: %q %v", got, ok)
	}
	if _, ok := hidden.FilterRedirect(c, "GET", "/es/test"); ok {
		t.Error("other locale stays")
	}
	if _, ok := hidden.FilterRedirect(c, "GET", "/test"); ok {
		t.Error("no prefix stays")
	}
	if _, ok := hidden.FilterRedirect(c, "POST", "/en/test"); ok {
		t.Error("ignored method")
	}
	if _, ok := hidden.FilterRedirect(c, "GET", "/skipped"); ok {
		t.Error("ignored path")
	}
	if _, ok := newLoc(t, false).FilterRedirect(c, "GET", "/en/test"); ok {
		t.Error("visible default is not redirected")
	}
}

func TestRememberRules(t *testing.T) {
	hidden := newLoc(t, true)
	root := Context{Root: testRoot, URL: "http://localhost/"}

	// A saved locale redirects (the PHP test of the cookie middleware).
	d := hidden.Remember(root, "GET", "/", "es")
	if d.Redirect != "http://localhost/es" || d.Locale != "es" || d.Store {
		t.Errorf("saved locale: %+v", d)
	}
	// The hidden default stays where it is.
	if d := hidden.Remember(root, "GET", "/", "en"); d.Redirect != "" {
		t.Errorf("hidden default: %+v", d)
	}
	// A locale in the URL is stored and passes.
	if d := hidden.Remember(root, "GET", "/es/page", "en"); d.Redirect != "" || !d.Store || d.Locale != "es" {
		t.Errorf("url locale: %+v", d)
	}
	// Nothing saved: negotiate, store, redirect.
	neg := root
	neg.AcceptLanguage = "es-ES,es;q=0.9"
	if d := hidden.Remember(neg, "GET", "/", ""); d.Redirect != "http://localhost/es" || !d.Store || d.Locale != "es" {
		t.Errorf("negotiated: %+v", d)
	}
	neg.AcceptLanguage = "en"
	if d := hidden.Remember(neg, "GET", "/", ""); d.Redirect != "" || !d.Store || d.Locale != "en" {
		t.Errorf("negotiated default: %+v", d)
	}
	// Visible default and nothing saved: redirect to the current locale.
	vis := newLoc(t, false)
	if d := vis.Remember(Context{Root: testRoot, URL: "http://localhost/"}, "GET", "/", ""); d.Redirect != "http://localhost/en" || d.Store {
		t.Errorf("visible default: %+v", d)
	}
	// Ignored requests and unsupported stored values pass.
	if d := hidden.Remember(root, "POST", "/", "es"); d != (Decision{}) {
		t.Errorf("ignored: %+v", d)
	}
	if d := hidden.Remember(root, "GET", "/", "xx"); d.Redirect != "" {
		t.Errorf("unsupported stored: %+v", d)
	}
	// An alias in the URL is stored as given.
	al := newLoc(t, true, func(c *Config) { c.Mapping = map[string]string{"es": "espanol"} })
	if d := al.Remember(root, "GET", "/espanol/x", ""); d.Locale != "espanol" || !d.Store {
		t.Errorf("alias: %+v", d)
	}
	if d := al.Remember(root, "GET", "/", "espanol"); d.Redirect != "http://localhost/espanol" {
		t.Errorf("alias redirect: %+v", d)
	}
}
