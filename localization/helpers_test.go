package localization

import "testing"

const testRoot = "http://localhost"

var testTranslator = MapTranslator{
	"en": {
		"routes.about":        "about",
		"routes.view":         "view/{id}",
		"routes.view_project": "view/{id}/project/{project_id?}",
		"routes.manage":       "manage/{file_id?}",
	},
	"es": {
		"routes.about":        "acerca",
		"routes.view":         "ver/{id}",
		"routes.view_project": "ver/{id}/proyecto/{project_id?}",
		"routes.manage":       "administrar/{file_id?}",
	},
}

var testPatterns = []string{
	"/",
	"test",
	"about",
	"view/{id}",
	"view/{id}/project/{project_id?}",
	"manage/{file_id?}",
}

func newLoc(t *testing.T, hide bool, mutate ...func(*Config)) *Localization {
	t.Helper()
	locales, missing := Pick("en", "es")
	if len(missing) > 0 {
		t.Fatalf("missing %v", missing)
	}
	cfg := DefaultConfig()
	cfg.Locales = locales
	cfg.HideDefaultLocaleInURL = hide
	for _, m := range mutate {
		m(&cfg)
	}
	l, err := New(cfg, WithTranslator(testTranslator))
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"routes.about", "routes.view", "routes.view_project", "routes.manage"} {
		l.Trans(k, "en")
	}
	return l
}

func ctx() Context {
	return Context{Locale: "en", Root: testRoot, Patterns: testPatterns}
}
