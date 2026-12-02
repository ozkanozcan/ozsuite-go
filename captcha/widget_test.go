package captcha_test

import (
	"strings"
	"testing"

	"github.com/ozkanozcan/ozsuite-go/captcha"
)

func widgetClient(t *testing.T, cfg captcha.Config) *captcha.Client {
	t.Helper()
	cfg.Secret = "s"
	c, err := captcha.New(cfg)
	if err != nil {
		t.Fatal(err)
	}

	return c
}

func TestScriptTag(t *testing.T) {
	tests := []struct {
		name string
		cfg  captcha.Config
		want string
	}{
		{"v2", captcha.Config{Driver: captcha.DriverRecaptcha}, `<script src="https://www.google.com/recaptcha/api.js" async defer></script>`},
		{"v2 language", captcha.Config{Driver: captcha.DriverRecaptcha, Language: "tr"}, `<script src="https://www.google.com/recaptcha/api.js?hl=tr" async defer></script>`},
		{"v3 render", captcha.Config{Driver: captcha.DriverRecaptchaV3, SiteKey: "key1"}, `<script src="https://www.google.com/recaptcha/api.js?render=key1" async defer></script>`},
		{"v3 render and language", captcha.Config{Driver: captcha.DriverRecaptchaV3, SiteKey: "key1", Language: "tr"}, `<script src="https://www.google.com/recaptcha/api.js?render=key1&amp;hl=tr" async defer></script>`},
		{"turnstile", captcha.Config{Driver: captcha.DriverTurnstile, Language: "tr"}, `<script src="https://challenges.cloudflare.com/turnstile/v0/api.js" async defer></script>`},
		{"hcaptcha", captcha.Config{Driver: captcha.DriverHCaptcha}, `<script src="https://js.hcaptcha.com/1/api.js" async defer></script>`},
		{"hcaptcha language", captcha.Config{Driver: captcha.DriverHCaptcha, Language: "tr"}, `<script src="https://js.hcaptcha.com/1/api.js?hl=tr" async defer></script>`},
		{"language is escaped", captcha.Config{Driver: captcha.DriverRecaptcha, Language: `a"b&c`}, `<script src="https://www.google.com/recaptcha/api.js?hl=a%22b%26c" async defer></script>`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := string(widgetClient(t, tt.cfg).ScriptTag()); got != tt.want {
				t.Errorf("got  %s\nwant %s", got, tt.want)
			}
		})
	}
}

func TestWidget(t *testing.T) {
	tests := []struct {
		name   string
		cfg    captcha.Config
		action string
		want   string
	}{
		{"v2", captcha.Config{Driver: captcha.DriverRecaptcha, SiteKey: "k"}, "", `<div class="g-recaptcha" data-sitekey="k"></div>`},
		{"v2 theme and size", captcha.Config{Driver: captcha.DriverRecaptcha, SiteKey: "k", Theme: "dark", Size: "compact"}, "", `<div class="g-recaptcha" data-sitekey="k" data-theme="dark" data-size="compact"></div>`},
		{"hcaptcha", captcha.Config{Driver: captcha.DriverHCaptcha, SiteKey: "k", Theme: "dark"}, "", `<div class="h-captcha" data-sitekey="k" data-theme="dark"></div>`},
		{"turnstile", captcha.Config{Driver: captcha.DriverTurnstile, SiteKey: "k"}, "", `<div class="cf-turnstile" data-sitekey="k"></div>`},
		{"turnstile action and language", captcha.Config{Driver: captcha.DriverTurnstile, SiteKey: "k", Language: "tr", Size: "compact"}, "login", `<div class="cf-turnstile" data-sitekey="k" data-size="compact" data-language="tr" data-action="login"></div>`},
		{"turnstile falls back to the expected action", captcha.Config{Driver: captcha.DriverTurnstile, SiteKey: "k", ExpectedAction: "signup"}, "", `<div class="cf-turnstile" data-sitekey="k" data-action="signup"></div>`},
		{"turnstile explicit action wins", captcha.Config{Driver: captcha.DriverTurnstile, SiteKey: "k", ExpectedAction: "signup"}, "login", `<div class="cf-turnstile" data-sitekey="k" data-action="login"></div>`},
		{"site key is escaped", captcha.Config{Driver: captcha.DriverRecaptcha, SiteKey: `"><script>x</script>`}, "", `<div class="g-recaptcha" data-sitekey="&#34;&gt;&lt;script&gt;x&lt;/script&gt;"></div>`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := string(widgetClient(t, tt.cfg).Widget(tt.action)); got != tt.want {
				t.Errorf("got  %s\nwant %s", got, tt.want)
			}
		})
	}
}

func TestWidgetV3(t *testing.T) {
	c := widgetClient(t, captcha.Config{Driver: captcha.DriverRecaptchaV3, SiteKey: "site_key-1", ExpectedAction: "home"})

	out := string(c.Widget("login"))
	for _, want := range []string{
		`<input type="hidden" name="g-recaptcha-response" class="captcha-response">`,
		`grecaptcha.execute('site_key-1',{action:'login'})`,
		`setInterval(function(){grecaptcha.ready(run);},100000)`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in %s", want, out)
		}
	}
	if got := string(c.Widget("")); !strings.Contains(got, `{action:'home'}`) {
		t.Errorf("expected action fallback: %s", got)
	}
}

func TestWidgetV3FiltersScriptInjection(t *testing.T) {
	c := widgetClient(t, captcha.Config{Driver: captcha.DriverRecaptchaV3, SiteKey: `k');alert(1);('`})

	out := string(c.Widget(`x'});alert(2);({a:'`))
	if strings.Contains(out, "alert") && (strings.Contains(out, "');") || strings.Contains(out, "'});")) {
		t.Errorf("unfiltered value in script: %s", out)
	}
	if !strings.Contains(out, `grecaptcha.execute('kalert1',{action:'xalert2a'})`) {
		t.Errorf("unexpected filtering result: %s", out)
	}
}
