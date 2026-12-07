package captcha_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/fstest"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"
	"go.laravel.com/routing"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"
	"go.laravel.com/webtest"

	"github.com/ozkanozcan/ozsuite-go/laravelgo/captcha"
)

type request struct {
	Path string
	Form url.Values
}

// fakeProvider is an httptest siteverify server. The answer depends on the
// token: "good" passes, "low" scores 0.1, anything else is rejected.
type fakeProvider struct {
	*httptest.Server
	mu       sync.Mutex
	requests []request
	override func(token string) (int, string)
}

func newProvider(t *testing.T) *fakeProvider {
	t.Helper()

	f := &fakeProvider{}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		form, _ := url.ParseQuery(string(raw))

		f.mu.Lock()
		f.requests = append(f.requests, request{Path: r.URL.Path, Form: form})
		override := f.override
		f.mu.Unlock()

		status, body := 200, `{"success":false,"error-codes":["invalid-input-response"]}`
		switch token := form.Get("response"); token {
		case "good":
			body = `{"success":true,"score":0.9,"action":"login","hostname":"example.com"}`
		case "low":
			body = `{"success":true,"score":0.1,"action":"login","hostname":"example.com"}`
		default:
			if override != nil {
				status, body = override(token)
			}
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(f.Close)

	return f
}

func (f *fakeProvider) all() []request {
	f.mu.Lock()
	defer f.mu.Unlock()

	return append([]request(nil), f.requests...)
}

func (f *fakeProvider) last(t *testing.T) request {
	t.Helper()
	all := f.all()
	if len(all) == 0 {
		t.Fatal("no request reached the provider")
	}

	return all[len(all)-1]
}

func env(f *fakeProvider, extra map[string]string) map[string]string {
	vars := map[string]string{
		"CAPTCHA_DRIVER":     "turnstile",
		"CAPTCHA_SITE_KEY":   "site-key",
		"CAPTCHA_SECRET":     "secret-key",
		"CAPTCHA_VERIFY_URL": f.URL + "/siteverify",
	}
	for k, v := range extra {
		vars[k] = v
	}

	return vars
}

// login is a form with the token in the Turnstile field.
type login struct {
	Email   string `json:"email"`
	Captcha string `json:"cf-turnstile-response"`
}

func (f *login) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Email, rule.Required),
		rule.Field(&f.Captcha, captcha.Rule{}),
	)
}

// strict requires the login action and a high score.
type strict struct {
	Captcha string `json:"cf-turnstile-response"`
}

func (f *strict) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Captcha, captcha.Rule{Action: "login", MinScore: 0.95, Hostname: "example.com"}))
}

func handle[T any](r *web.Request) *web.Response {
	if _, err := r.Validate[T](); err != nil {
		return web.Fail(err)
	}

	return web.JSON(map[string]bool{"ok": true})
}

const formView = `<form>{{captchaWidget "login"}}</form>{{captchaScript}}`

func app(t *testing.T, vars map[string]string, configure ...func(*captcha.Config)) *laraveltest.Client {
	t.Helper()

	return laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{captcha.New(configure...)},
		Views: fstest.MapFS{
			"form.html":  {Data: []byte(formView)},
			"plain.html": {Data: []byte(`<p>{{captchaWidget}}</p>`)},
		},
		Routes: laravel.Routes{
			Bare: func(route *routing.Router, _ *config.Config) {
				route.Post("/login", handle[login])
				route.Post("/strict", handle[strict])
				route.Post("/contact", func(r *web.Request) *web.Response { return web.JSON("sent") }).
					Middleware(captcha.Require{})
				route.Post("/contact-login", func(r *web.Request) *web.Response { return web.JSON("sent") }).
					Middleware(captcha.Require{Action: "login", MinScore: 0.2, Hostname: "example.com"})
				route.Post("/contact-hosts", func(r *web.Request) *web.Response { return web.JSON("sent") }).
					Middleware(captcha.Require{Hostnames: []string{"example.com", "shop.test"}})
				route.Get("/form", func(r *web.Request) *web.Response { return web.View("form", nil) })
				route.Get("/plain", func(r *web.Request) *web.Response { return web.View("plain", nil) })
				route.Get("/ip", func(r *web.Request) *web.Response { return web.JSON(captcha.ClientIP(r)) })
			},
		},
	}, laraveltest.Env(vars))
}

func postLogin(c *laraveltest.Client, token string) *webtest.Response {
	return c.PostJSON("/login", map[string]string{"email": "ada@example.com", "cf-turnstile-response": token})
}

func TestRegisterReadsTheEnvironment(t *testing.T) {
	f := newProvider(t)
	client := app(t, env(f, map[string]string{
		"CAPTCHA_DRIVER": "recaptcha_v3", "CAPTCHA_SCORE_THRESHOLD": "0.8", "CAPTCHA_EXPECTED_ACTION": "login",
		"CAPTCHA_HOSTNAME": "example.com", "CAPTCHA_SEND_IP": "false", "CAPTCHA_TIMEOUT": "7",
		"CAPTCHA_CONNECT_TIMEOUT": "3", "CAPTCHA_LANGUAGE": "tr", "CAPTCHA_THEME": "dark", "CAPTCHA_SIZE": "compact",
	}))

	cfg := captcha.From(client.Context()).Config()
	if cfg.Driver != captcha.DriverRecaptchaV3 || cfg.SiteKey != "site-key" || cfg.Secret != "secret-key" ||
		cfg.ScoreThreshold != 0.8 || cfg.ExpectedAction != "login" || cfg.Hostname != "example.com" ||
		!cfg.OmitRemoteIP || cfg.Timeout.Seconds() != 7 || cfg.ConnectTimeout.Seconds() != 3 ||
		cfg.Language != "tr" || cfg.Theme != "dark" || cfg.Size != "compact" || cfg.VerifyURL != f.URL+"/siteverify" {
		t.Errorf("config = %v (%+v)", cfg, cfg)
	}
}

func TestRegisterReadsTheHostnameList(t *testing.T) {
	tests := []struct {
		name string
		vars map[string]string
		want []string
	}{
		{"unset", nil, nil},
		{"list with spaces and blanks", map[string]string{"CAPTCHA_HOSTNAMES": " a.test, ,b.test ,"}, []string{"a.test", "b.test"}},
		{"single", map[string]string{"CAPTCHA_HOSTNAMES": "a.test"}, []string{"a.test"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := app(t, env(newProvider(t), tt.vars))

			if got := captcha.From(client.Context()).Config().Hostnames; !slices.Equal(got, tt.want) {
				t.Errorf("Hostnames = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestHostnameAllowListFromTheEnvironment(t *testing.T) {
	// The fake provider's "good" token was solved on example.com.
	tests := []struct {
		name string
		vars map[string]string
		want int
	}{
		{"in the list", map[string]string{"CAPTCHA_HOSTNAMES": "shop.test, Example.com."}, 200},
		{"not in the list", map[string]string{"CAPTCHA_HOSTNAMES": "shop.test,other.test"}, 422},
		{"look-alike host", map[string]string{"CAPTCHA_HOSTNAMES": "notexample.com"}, 422},
		{"single and list combine", map[string]string{"CAPTCHA_HOSTNAME": "shop.test", "CAPTCHA_HOSTNAMES": "example.com"}, 200},
		{"single alone still works", map[string]string{"CAPTCHA_HOSTNAME": "shop.test"}, 422},
		{"no list: no check", nil, 200},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := app(t, env(newProvider(t), tt.vars))

			if res := postLogin(client, "good"); res.Status != tt.want {
				t.Errorf("status = %d, want %d (body %s)", res.Status, tt.want, res.Body)
			}
		})
	}
}

func TestRequireHostnamesOverrideTheEnvironment(t *testing.T) {
	f := newProvider(t)
	client := app(t, env(f, map[string]string{"CAPTCHA_HOSTNAMES": "other.test"}))

	// Configured list rejects example.com, the route's own list accepts it.
	postLogin(client, "good").AssertUnprocessable()
	client.PostJSON("/contact-hosts", map[string]string{"cf-turnstile-response": "good"}).AssertOK()

	f.mu.Lock()
	f.override = func(string) (int, string) { return 200, `{"success":true,"hostname":"evil.test"}` }
	f.mu.Unlock()
	client.PostJSON("/contact-hosts", map[string]string{"cf-turnstile-response": "other"}).AssertUnprocessable()
}

func TestOnlyHTTP200IsASuccessfulAnswer(t *testing.T) {
	f := newProvider(t)
	client := app(t, env(f, nil))

	postLogin(client, "good").AssertOK()

	f.mu.Lock()
	f.override = func(string) (int, string) { return 201, `{"success":true,"hostname":"example.com"}` }
	f.mu.Unlock()
	res := postLogin(client, "created")
	if res.Status < 500 {
		t.Errorf("status = %d, want a server error for a non-200 success (body %s)", res.Status, res.Body)
	}

	f.mu.Lock()
	f.override = func(string) (int, string) { return 200, `{"success":true,"hostname":"example.com"}` }
	f.mu.Unlock()
	postLogin(client, "ok").AssertOK()
}

func TestRegisterDefaults(t *testing.T) {
	client := app(t, map[string]string{"CAPTCHA_SECRET": "secret-key"})

	cfg := captcha.From(client.Context()).Config()
	if cfg.Driver != captcha.DriverRecaptcha || cfg.ScoreThreshold != 0.5 || cfg.OmitRemoteIP ||
		cfg.Timeout.Seconds() != 10 || cfg.ConnectTimeout.Seconds() != 5 || cfg.VerifyURL != "" {
		t.Errorf("defaults = %+v", cfg)
	}
}

func TestRegisterFailsWithoutSecret(t *testing.T) {
	for name, vars := range map[string]map[string]string{
		"nothing":      {},
		"only keys":    {"CAPTCHA_SITE_KEY": "site-key", "CAPTCHA_DRIVER": "turnstile"},
		"empty secret": {"CAPTCHA_SECRET": ""},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := laravel.New(laravel.Options{
				Packages: []laravel.Package{captcha.New()},
				Env:      config.NewEnv(vars),
			})
			if err == nil {
				t.Fatal("expected the application to refuse to start")
			}
			if !strings.Contains(err.Error(), "CAPTCHA_SECRET") {
				t.Errorf("error %q does not mention CAPTCHA_SECRET", err)
			}
			if !errors.Is(err, captcha.ErrMissingSecret) || !errors.Is(err, captcha.ErrInvalidConfig) {
				t.Errorf("error does not wrap the core sentinels: %v", err)
			}
		})
	}
}

func TestRegisterRejectsInvalidSettings(t *testing.T) {
	for name, vars := range map[string]map[string]string{
		"unknown driver":    {"CAPTCHA_DRIVER": "friendlycaptcha"},
		"score not a float": {"CAPTCHA_SCORE_THRESHOLD": "high"},
		"score above one":   {"CAPTCHA_SCORE_THRESHOLD": "1.5"},
		"send ip not bool":  {"CAPTCHA_SEND_IP": "maybe"},
		"bad verify URL":    {"CAPTCHA_VERIFY_URL": "not a url"},
		"bad timeout":       {"CAPTCHA_TIMEOUT": "soon"},
	} {
		t.Run(name, func(t *testing.T) {
			vars["CAPTCHA_SECRET"] = "secret-key"
			if _, err := laravel.New(laravel.Options{Packages: []laravel.Package{captcha.New()}, Env: config.NewEnv(vars)}); err == nil {
				t.Fatal("expected the application to refuse to start")
			}
		})
	}
}

func TestConfigureFunctionsOverrideTheEnvironment(t *testing.T) {
	f := newProvider(t)
	other := newProvider(t)

	client := app(t, env(f, nil), func(c *captcha.Config) {
		c.Driver = captcha.DriverHCaptcha
		c.VerifyURL = other.URL + "/other"
	}, func(c *captcha.Config) { c.Theme = "dark" })

	cc := captcha.From(client.Context())
	if _, err := cc.Verify(client.Context(), "good", ""); err != nil {
		t.Fatal(err)
	}
	if len(f.all()) != 0 || len(other.all()) != 1 || other.last(t).Path != "/other" {
		t.Fatalf("verify URL override ignored: env server %d, override server %d", len(f.all()), len(other.all()))
	}
	if cc.Driver() != captcha.DriverHCaptcha || cc.Config().Theme != "dark" {
		t.Errorf("config = %+v", cc.Config())
	}
}

func TestConfigureCanSupplyTheSecret(t *testing.T) {
	f := newProvider(t)
	client := app(t, map[string]string{"CAPTCHA_VERIFY_URL": f.URL}, func(c *captcha.Config) { c.Secret = "from-code" })

	if _, err := captcha.From(client.Context()).Verify(client.Context(), "good", ""); err != nil {
		t.Fatal(err)
	}
	if got := f.last(t).Form.Get("secret"); got != "from-code" {
		t.Errorf("secret = %q", got)
	}
}

func TestRegisterIsRepeatable(t *testing.T) {
	f := newProvider(t)
	pkg := captcha.New()

	for range 2 {
		client := laraveltest.New(t, laravel.Options{Packages: []laravel.Package{pkg}}, laraveltest.Env(env(f, nil)))
		if _, err := captcha.From(client.Context()).Verify(client.Context(), "good", ""); err != nil {
			t.Fatal(err)
		}
	}
	if pkg.Client() == nil {
		t.Error("Client() is nil after Register")
	}
	if captcha.New().Client() != nil {
		t.Error("Client() must be nil before Register")
	}
}

func TestRuleAcceptsAValidToken(t *testing.T) {
	f := newProvider(t)
	client := app(t, env(f, nil))

	postLogin(client, "good").AssertOK()

	req := f.last(t)
	if req.Path != "/siteverify" || req.Form.Get("response") != "good" || req.Form.Get("secret") != "secret-key" {
		t.Errorf("request = %+v", req)
	}
}

func TestRuleRejectsABadToken(t *testing.T) {
	f := newProvider(t)
	client := app(t, env(f, nil))

	postLogin(client, "nonsense").
		AssertUnprocessable().
		AssertInvalidMessage("cf-turnstile-response", captcha.FailureMessage)
}

func TestRuleRunsOnAMissingToken(t *testing.T) {
	f := newProvider(t)
	client := app(t, env(f, nil))

	client.PostJSON("/login", map[string]string{"email": "ada@example.com"}).
		AssertUnprocessable().
		AssertInvalid("cf-turnstile-response")
	client.PostJSON("/login", map[string]string{"email": "ada@example.com", "cf-turnstile-response": "   "}).
		AssertUnprocessable().
		AssertInvalid("cf-turnstile-response")

	if n := len(f.all()); n != 0 {
		t.Errorf("a missing token must not reach the provider, %d requests", n)
	}
}

func TestRuleRejectsALowScore(t *testing.T) {
	f := newProvider(t)
	client := app(t, env(f, map[string]string{"CAPTCHA_DRIVER": "recaptcha_v3"}))

	postLogin(client, "low").AssertUnprocessable().AssertInvalid("cf-turnstile-response")
	postLogin(client, "good").AssertOK()
}

func TestRuleOverrides(t *testing.T) {
	f := newProvider(t)
	client := app(t, env(f, map[string]string{"CAPTCHA_DRIVER": "recaptcha_v3"}))

	// The "good" answer scores 0.9, below the rule's own 0.95.
	client.PostJSON("/strict", map[string]string{"cf-turnstile-response": "good"}).AssertUnprocessable()

	f.mu.Lock()
	f.override = func(string) (int, string) {
		return 200, `{"success":true,"score":0.99,"action":"login","hostname":"example.com"}`
	}
	f.mu.Unlock()
	client.PostJSON("/strict", map[string]string{"cf-turnstile-response": "great"}).AssertOK()

	f.mu.Lock()
	f.override = func(string) (int, string) {
		return 200, `{"success":true,"score":0.99,"action":"signup","hostname":"example.com"}`
	}
	f.mu.Unlock()
	client.PostJSON("/strict", map[string]string{"cf-turnstile-response": "great"}).AssertUnprocessable()

	f.mu.Lock()
	f.override = func(string) (int, string) {
		return 200, `{"success":true,"score":0.99,"action":"login","hostname":"evil.test"}`
	}
	f.mu.Unlock()
	client.PostJSON("/strict", map[string]string{"cf-turnstile-response": "great"}).AssertUnprocessable()
}

func TestRuleBrokenSetupIsNotTheVisitorsFault(t *testing.T) {
	tests := []struct {
		name       string
		status     int
		body       string
		wantStatus int
	}{
		{"wrong secret", 200, `{"success":false,"error-codes":["invalid-input-secret"]}`, 500},
		{"bad request", 400, `{"success":false,"error-codes":["bad-request"]}`, 500},
		{"provider internal error", 200, `{"success":false,"error-codes":["internal-error"]}`, 503},
		{"provider returns garbage", 200, `<html>`, 503},
		{"provider is down", 502, `Bad Gateway`, 503},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newProvider(t)
			f.override = func(string) (int, string) { return tt.status, tt.body }
			client := app(t, env(f, nil))

			res := postLogin(client, "anything")
			if res.Status != tt.wantStatus {
				t.Errorf("status = %d, want %d (body %s)", res.Status, tt.wantStatus, res.Body)
			}
			if captcha.IsVerificationFailure(res.Cause) {
				t.Errorf("cause %v must not be a verification failure", res.Cause)
			}
			if strings.Contains(res.Body, "secret-key") {
				t.Error("the response leaks the secret")
			}
		})
	}
}

func TestRuleProviderUnreachable(t *testing.T) {
	dead := httptest.NewServer(http.NotFoundHandler())
	url := dead.URL
	dead.Close()

	client := app(t, map[string]string{"CAPTCHA_SECRET": "secret-key", "CAPTCHA_VERIFY_URL": url, "CAPTCHA_DRIVER": "turnstile"})
	res := postLogin(client, "tok")
	if res.Status != 503 {
		t.Fatalf("status = %d, body %s", res.Status, res.Body)
	}
}

func TestRuleReturnsTheErrorOutsideARequest(t *testing.T) {
	dead := httptest.NewServer(http.NotFoundHandler())
	url := dead.URL
	dead.Close()

	client := app(t, map[string]string{"CAPTCHA_SECRET": "secret-key", "CAPTCHA_VERIFY_URL": url})
	form := &login{Email: "a@b.c", Captcha: "tok"}
	_, err := validation.Validate(client.Context(), form, rule.Field(&form.Captcha, captcha.Rule{}))
	var webErr *web.Error
	if !errors.As(err, &webErr) || webErr.Status != 503 {
		t.Fatalf("err = %v", err)
	}
}

func TestRuleCancelledContext(t *testing.T) {
	f := newProvider(t)
	client := app(t, env(f, nil))

	ctx, cancel := context.WithCancel(client.Context())
	cancel()
	form := &login{Captcha: "good"}
	_, err := validation.Validate(ctx, form, rule.Field(&form.Captcha, captcha.Rule{}))
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v", err)
	}
	var webErr *web.Error
	if errors.As(err, &webErr) {
		t.Error("a cancelled request must not become an HTTP error")
	}
}

func TestRuleWithClientIPOutsideARequest(t *testing.T) {
	f := newProvider(t)
	client := app(t, env(f, nil))

	ctx := captcha.WithClientIP(client.Context(), "198.51.100.9")
	form := &login{Captcha: "good"}
	errs, err := validation.Validate(ctx, form, rule.Field(&form.Captcha, captcha.Rule{}))
	if err != nil || len(errs) != 0 {
		t.Fatalf("errs = %v, err = %v", errs, err)
	}
	if got := f.last(t).Form.Get("remoteip"); got != "198.51.100.9" {
		t.Errorf("remoteip = %q", got)
	}

	form = &login{Captcha: "bad"}
	errs, err = validation.Validate(ctx, form, rule.Field(&form.Captcha, captcha.Rule{}))
	if err != nil || len(errs.Messages("cf-turnstile-response")) != 1 || errs.Messages("cf-turnstile-response")[0] != captcha.FailureMessage {
		t.Fatalf("errs = %v, err = %v", errs, err)
	}
}

func TestRuleMessageCanBeReplaced(t *testing.T) {
	f := newProvider(t)
	client := app(t, env(f, nil))

	form := &login{Captcha: "bad"}
	errs, err := validation.Validate(client.Context(), form,
		rule.Field(&form.Captcha, rule.Message(captcha.Rule{}, "Please prove you are human.")))
	if err != nil || errs.Messages("cf-turnstile-response")[0] != "Please prove you are human." {
		t.Fatalf("errs = %v, err = %v", errs, err)
	}
}

func TestVisitorIPIsSentToTheProvider(t *testing.T) {
	f := newProvider(t)
	client := app(t, env(f, nil))

	postLogin(client.WithIP("203.0.113.5"), "good").AssertOK()
	if got := f.last(t).Form.Get("remoteip"); got != "203.0.113.5" {
		t.Errorf("remoteip = %q", got)
	}

	client.WithIP("203.0.113.5").Get("/ip").AssertOK().AssertJSON("203.0.113.5")
}

func TestSendIPFalseOmitsTheIPAndTheMiddleware(t *testing.T) {
	f := newProvider(t)
	client := app(t, env(f, map[string]string{"CAPTCHA_SEND_IP": "false"}))

	postLogin(client.WithIP("203.0.113.5"), "good").AssertOK()
	if got := f.last(t).Form.Get("remoteip"); got != "" {
		t.Errorf("remoteip = %q, want none", got)
	}
	client.WithIP("203.0.113.5").Get("/ip").AssertOK().AssertJSON("")
}

func TestClientIPHelpers(t *testing.T) {
	if got := captcha.ClientIP(context.Background()); got != "" {
		t.Errorf("empty context: %q", got)
	}
	ctx := captcha.WithClientIP(context.Background(), "192.0.2.1")
	if got := captcha.ClientIP(ctx); got != "192.0.2.1" {
		t.Errorf("ClientIP = %q", got)
	}
	if got := captcha.ClientIP(captcha.WithClientIP(ctx, "192.0.2.2")); got != "192.0.2.2" {
		t.Errorf("replaced ClientIP = %q", got)
	}
}

func TestRequireMiddleware(t *testing.T) {
	tests := []struct {
		name       string
		env        map[string]string
		send       func(c *laraveltest.Client) *webtest.Response
		wantStatus int
		wantToken  string
	}{
		{"header token", nil, func(c *laraveltest.Client) *webtest.Response {
			return c.WithHeader("X-Captcha-Token", "good").PostJSON("/contact", map[string]string{})
		}, 200, "good"},
		{"turnstile body field", nil, func(c *laraveltest.Client) *webtest.Response {
			return c.PostJSON("/contact", map[string]string{"cf-turnstile-response": "good"})
		}, 200, "good"},
		{"turnstile form field", nil, func(c *laraveltest.Client) *webtest.Response {
			return c.Post("/contact", url.Values{"cf-turnstile-response": {"good"}})
		}, 200, "good"},
		{"recaptcha field", map[string]string{"CAPTCHA_DRIVER": "recaptcha"}, func(c *laraveltest.Client) *webtest.Response {
			return c.PostJSON("/contact", map[string]string{"g-recaptcha-response": "good"})
		}, 200, "good"},
		{"hcaptcha field", map[string]string{"CAPTCHA_DRIVER": "hcaptcha"}, func(c *laraveltest.Client) *webtest.Response {
			return c.PostJSON("/contact", map[string]string{"h-captcha-response": "good"})
		}, 200, "good"},
		{"generic captcha_token", nil, func(c *laraveltest.Client) *webtest.Response {
			return c.PostJSON("/contact", map[string]string{"captcha_token": "good"})
		}, 200, "good"},
		{"header wins over the body", nil, func(c *laraveltest.Client) *webtest.Response {
			return c.WithHeader("X-Captcha-Token", "good").PostJSON("/contact", map[string]string{"cf-turnstile-response": "bad"})
		}, 200, "good"},
		{"another driver's field is ignored", nil, func(c *laraveltest.Client) *webtest.Response {
			return c.PostJSON("/contact", map[string]string{"g-recaptcha-response": "good"})
		}, 422, ""},
		{"missing token", nil, func(c *laraveltest.Client) *webtest.Response {
			return c.PostJSON("/contact", map[string]string{})
		}, 422, ""},
		{"bad token", nil, func(c *laraveltest.Client) *webtest.Response {
			return c.PostJSON("/contact", map[string]string{"cf-turnstile-response": "bad"})
		}, 422, "bad"},
		{"body that does not fit", nil, func(c *laraveltest.Client) *webtest.Response {
			return c.PostJSON("/contact", map[string]any{"cf-turnstile-response": 42})
		}, 422, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newProvider(t)
			client := app(t, env(f, tt.env))

			res := tt.send(client)
			if res.Status != tt.wantStatus {
				t.Fatalf("status = %d, want %d (body %s)", res.Status, tt.wantStatus, res.Body)
			}
			if tt.wantStatus == 422 && !strings.Contains(res.Body, captcha.FailureMessage) && tt.wantToken == "" && res.Cause == nil {
				t.Errorf("body = %s", res.Body)
			}
			if tt.wantToken != "" {
				if got := f.last(t).Form.Get("response"); got != tt.wantToken {
					t.Errorf("token = %q, want %q", got, tt.wantToken)
				}
			} else if len(f.all()) != 0 {
				t.Errorf("no token must not reach the provider: %v", f.all())
			}
		})
	}
}

func TestRequireSendsTheIPAndOverrides(t *testing.T) {
	f := newProvider(t)
	client := app(t, env(f, map[string]string{"CAPTCHA_DRIVER": "recaptcha_v3"}))

	client.WithIP("203.0.113.8").PostJSON("/contact-login", map[string]string{"g-recaptcha-response": "good"}).AssertOK()
	if got := f.last(t).Form.Get("remoteip"); got != "203.0.113.8" {
		t.Errorf("remoteip = %q", got)
	}

	// A wrong action is rejected even though the token is valid.
	f.mu.Lock()
	f.override = func(string) (int, string) {
		return 200, `{"success":true,"score":0.9,"action":"signup","hostname":"example.com"}`
	}
	f.mu.Unlock()
	client.PostJSON("/contact-login", map[string]string{"g-recaptcha-response": "other"}).AssertUnprocessable()
}

func TestRequireBrokenSetup(t *testing.T) {
	f := newProvider(t)
	f.override = func(string) (int, string) { return 200, `{"success":false,"error-codes":["invalid-input-secret"]}` }
	client := app(t, env(f, nil))

	client.WithHeader("X-Captcha-Token", "tok").PostJSON("/contact", map[string]string{}).AssertInternalServerError()

	f.mu.Lock()
	f.override = func(string) (int, string) { return 502, `oops` }
	f.mu.Unlock()
	client.WithHeader("X-Captcha-Token", "tok").PostJSON("/contact", map[string]string{}).AssertServiceUnavailable()
}

func TestViewFunctions(t *testing.T) {
	tests := []struct {
		name string
		env  map[string]string
		want []string
	}{
		{"turnstile", nil, []string{
			`<div class="cf-turnstile" data-sitekey="site-key" data-action="login"></div>`,
			`<script src="https://challenges.cloudflare.com/turnstile/v0/api.js" async defer></script>`,
		}},
		{"recaptcha v2", map[string]string{"CAPTCHA_DRIVER": "recaptcha", "CAPTCHA_LANGUAGE": "tr", "CAPTCHA_THEME": "dark"}, []string{
			`<div class="g-recaptcha" data-sitekey="site-key" data-theme="dark"></div>`,
			`<script src="https://www.google.com/recaptcha/api.js?hl=tr" async defer></script>`,
		}},
		{"recaptcha v3", map[string]string{"CAPTCHA_DRIVER": "recaptcha_v3"}, []string{
			`<input type="hidden" name="g-recaptcha-response" class="captcha-response">`,
			`grecaptcha.execute('site-key',{action:'login'})`,
			`<script src="https://www.google.com/recaptcha/api.js?render=site-key" async defer></script>`,
		}},
		{"hcaptcha", map[string]string{"CAPTCHA_DRIVER": "hcaptcha"}, []string{
			`<div class="h-captcha" data-sitekey="site-key"></div>`,
			`<script src="https://js.hcaptcha.com/1/api.js" async defer></script>`,
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := app(t, env(newProvider(t), tt.env))

			res := client.Get("/form").AssertOK()
			for _, want := range tt.want {
				if !strings.Contains(res.Body, want) {
					t.Errorf("missing %q in %s", want, res.Body)
				}
			}
			// The markup is trusted HTML: it must not be escaped again.
			if strings.Contains(res.Body, "&lt;") || strings.Contains(res.Body, "&#34;") {
				t.Errorf("the markup was escaped: %s", res.Body)
			}
		})
	}
}

func TestViewWidgetWithoutAnAction(t *testing.T) {
	client := app(t, env(newProvider(t), map[string]string{"CAPTCHA_EXPECTED_ACTION": "home"}))

	client.Get("/plain").AssertOK().AssertSee(`<div class="cf-turnstile" data-sitekey="site-key" data-action="home"></div>`)
}

func TestDebugLoggingDoesNotBreakVerification(t *testing.T) {
	f := newProvider(t)
	client := app(t, env(f, map[string]string{"CAPTCHA_LOGGING": "true"}))

	postLogin(client, "bad").AssertUnprocessable()
	postLogin(client, "good").AssertOK()
}

func TestErrorCategoriesAreReExported(t *testing.T) {
	f := newProvider(t)
	client := app(t, env(f, nil))
	cc := captcha.From(client.Context())

	_, err := cc.Verify(client.Context(), "", "")
	if !errors.Is(err, captcha.ErrMissingToken) || !captcha.IsVerificationFailure(err) {
		t.Errorf("missing token: %v", err)
	}

	_, err = cc.Verify(client.Context(), "bad", "")
	var api *captcha.APIError
	if !errors.Is(err, captcha.ErrRejected) || !errors.As(err, &api) || api.Codes[0] != captcha.ErrorCode("invalid-input-response") {
		t.Errorf("rejected: %v", err)
	}

	var v *captcha.Verification
	v, err = cc.Check(client.Context(), captcha.Check{Token: "good"})
	if err != nil || v.Hostname != "example.com" {
		t.Errorf("verification = %+v, err %v", v, err)
	}
}

func TestJSONBodyOfInvalidResponse(t *testing.T) {
	f := newProvider(t)
	client := app(t, env(f, nil))

	res := postLogin(client, "bad")
	var body struct {
		Errors map[string][]string `json:"errors"`
	}
	if err := json.Unmarshal([]byte(res.Body), &body); err != nil {
		t.Fatalf("body %s: %v", res.Body, err)
	}
	if got := body.Errors["cf-turnstile-response"]; len(got) != 1 || got[0] != captcha.FailureMessage {
		t.Errorf("errors = %v", body.Errors)
	}
}
