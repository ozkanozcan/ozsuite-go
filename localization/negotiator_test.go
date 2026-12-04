package localization

import "testing"

func fullLocalization(t *testing.T, mutate ...func(*Config)) *Localization {
	t.Helper()
	locales, missing := Pick("en", "en-GB", "en-US", "fr", "fr-CA", "az", "zh", "zh-Hant", "es", "uk", "tr")
	if len(missing) > 0 {
		t.Fatalf("missing %v", missing)
	}
	cfg := DefaultConfig()
	cfg.Locales = locales
	for _, m := range mutate {
		m(&cfg)
	}
	l, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	return l
}

// Vectors of the PHP package's language negotiation tests.
func TestNegotiate(t *testing.T) {
	l := fullLocalization(t)
	for in, want := range map[string]string{
		"en-GB":              "en-GB",
		"en-US":              "en-US",
		"en-ZA":              "en",
		"en":                 "en",
		"az-AZ":              "az",
		"fr-CA,fr;q=0.8":     "fr-CA",
		"fr-150":             "fr",
		"zh-Hant-cn":         "zh-Hant",
		"zh-cn":              "zh",
		"tr;q=0.4, es;q=0.9": "es",
		"de,es;q=0.5":        "es",
		"*":                  "en",
		"de":                 "en",
		"":                   "en",
		"es, tr":             "es",
		"tr, es":             "tr",
		"en_GB":              "en",
		"tr-TR":              "tr",
	} {
		if got := l.Negotiate(in, ""); got != want {
			t.Errorf("Negotiate(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestNegotiateMappingAndRemoteHost(t *testing.T) {
	loc, _ := Pick("en", "es")
	uk := Locale{Code: "uk", Name: "Ukrainian", Script: "Cyrl"}
	cfg := DefaultConfig()
	cfg.Locales = append(loc, uk)
	cfg.Mapping = map[string]string{"en-GB": "uk"}
	l, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if got := l.Negotiate("en-GB", ""); got != "uk" {
		t.Errorf("mapping alias = %q", got)
	}
	if got := l.Negotiate("", "host.example.es"); got != "es" {
		t.Errorf("remote host = %q", got)
	}
	if got := l.Negotiate("de", "host.example.com"); got != "en" {
		t.Errorf("fallback = %q", got)
	}
	// The exact code wins over its mapped URL alias.
	cfg2 := DefaultConfig()
	cfg2.Locales, _ = Pick("en-GB", "es")
	cfg2.DefaultLocale = "en-GB"
	cfg2.Mapping = map[string]string{"en-GB": "en"}
	l2, err := New(cfg2)
	if err != nil {
		t.Fatal(err)
	}
	if got := l2.Negotiate("en-GB", ""); got != "en-GB" {
		t.Errorf("exact code = %q", got)
	}
}

func TestAcceptedLanguagesOrder(t *testing.T) {
	got := acceptedLanguages("fr-CA,fr;q=0.8, en;q=0.5")
	var tags []string
	for _, m := range got {
		tags = append(tags, m.tag)
	}
	want := []string{"fr-CA", "fr", "en"}
	if len(tags) != 3 || tags[0] != want[0] || tags[1] != want[1] || tags[2] != want[2] {
		t.Errorf("tags = %v", tags)
	}
	if acceptedLanguages("  ") != nil {
		t.Error("blank header has no matches")
	}
}

func TestCanonicalize(t *testing.T) {
	for in, want := range map[string]string{
		"en-gb": "en_GB", "EN_us": "en_US", "zh-hans-cn": "zh_Hans_CN", "fr": "fr", "*": "*", "": "",
	} {
		if got := canonicalize(in); got != want {
			t.Errorf("canonicalize(%q) = %q, want %q", in, got, want)
		}
	}
}
