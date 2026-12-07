package captcha_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ozkanozcan/ozsuite-go/captcha"
)

func newClient(t *testing.T, cfg captcha.Config, f *fake, opts ...captcha.Option) *captcha.Client {
	t.Helper()
	if cfg.Secret == "" {
		cfg.Secret = "secret-key"
	}
	if f != nil {
		opts = append([]captcha.Option{captcha.WithVerifyURL(f.URL + "/siteverify")}, opts...)
	}
	c, err := captcha.New(cfg, opts...)
	if err != nil {
		t.Fatal(err)
	}

	return c
}

func TestRequestShape(t *testing.T) {
	tests := []struct {
		name       string
		cfg        captcha.Config
		check      captcha.Check
		wantIP     string
		wantSiteky string
	}{
		{"recaptcha with ip", captcha.Config{Driver: captcha.DriverRecaptcha}, captcha.Check{Token: "tok", RemoteIP: "203.0.113.7"}, "203.0.113.7", ""},
		{"no ip given", captcha.Config{Driver: captcha.DriverRecaptcha}, captcha.Check{Token: "tok"}, "", ""},
		{"ip omitted by config", captcha.Config{OmitRemoteIP: true}, captcha.Check{Token: "tok", RemoteIP: "203.0.113.7"}, "", ""},
		{"turnstile", captcha.Config{Driver: captcha.DriverTurnstile}, captcha.Check{Token: "tok"}, "", ""},
		{"hcaptcha sends the site key", captcha.Config{Driver: captcha.DriverHCaptcha, SiteKey: "site-1"}, captcha.Check{Token: "tok"}, "", "site-1"},
		{"token is trimmed", captcha.Config{}, captcha.Check{Token: "  tok \n"}, "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFake(t, 200, `{"success":true}`)
			c := newClient(t, tt.cfg, f)

			if _, err := c.Check(context.Background(), tt.check); err != nil {
				t.Fatal(err)
			}
			req := f.last(t)
			if req.Method != "POST" || req.Path != "/siteverify" {
				t.Errorf("request = %s %s", req.Method, req.Path)
			}
			if ct := req.Header.Get("Content-Type"); ct != "application/x-www-form-urlencoded" {
				t.Errorf("content type = %q", ct)
			}
			if req.Form.Get("secret") != "secret-key" || req.Form.Get("response") != "tok" {
				t.Errorf("form = %v", req.Form)
			}
			if got := req.Form.Get("remoteip"); got != tt.wantIP {
				t.Errorf("remoteip = %q, want %q", got, tt.wantIP)
			}
			if got := req.Form.Get("sitekey"); got != tt.wantSiteky {
				t.Errorf("sitekey = %q, want %q", got, tt.wantSiteky)
			}
		})
	}
}

func TestSuccessParsing(t *testing.T) {
	f := newFake(t, 200, `{"success":true,"score":0.9,"action":"login","hostname":"example.com","challenge_ts":"2026-12-01T10:00:00Z"}`)
	c := newClient(t, captcha.Config{Driver: captcha.DriverRecaptchaV3}, f)

	v, err := c.Verify(context.Background(), "tok", "")
	if err != nil {
		t.Fatal(err)
	}
	if v.Score != 0.9 || v.Action != "login" || v.Hostname != "example.com" || v.ChallengeTS != "2026-12-01T10:00:00Z" {
		t.Errorf("verification = %+v", v)
	}
}

func TestDefaultVerifyURLs(t *testing.T) {
	want := map[captcha.Driver]string{
		captcha.DriverRecaptcha:   "https://www.google.com/recaptcha/api/siteverify",
		captcha.DriverRecaptchaV3: "https://www.google.com/recaptcha/api/siteverify",
		captcha.DriverTurnstile:   "https://challenges.cloudflare.com/turnstile/v0/siteverify",
		captcha.DriverHCaptcha:    "https://api.hcaptcha.com/siteverify",
	}
	for driver, url := range want {
		if got := driver.VerifyURL(); got != url {
			t.Errorf("%s verify URL = %q", driver, got)
		}
	}

	// Without an override the client talks to the provider: rewrite the
	// request in a transport instead of touching the network.
	var seen string
	rt := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		seen = r.URL.String()

		return &http.Response{StatusCode: 200, Body: nopBody(`{"success":true}`), Header: http.Header{}}, nil
	})
	c, err := captcha.New(captcha.Config{Driver: captcha.DriverTurnstile, Secret: "s"}, captcha.WithHTTPClient(&http.Client{Transport: rt}))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Verify(context.Background(), "tok", ""); err != nil {
		t.Fatal(err)
	}
	if seen != "https://challenges.cloudflare.com/turnstile/v0/siteverify" {
		t.Errorf("default URL = %q", seen)
	}
}

func TestConfigVerifyURLAndOptionPrecedence(t *testing.T) {
	a := newFake(t, 200, `{"success":true}`)
	b := newFake(t, 200, `{"success":true}`)

	c, err := captcha.New(captcha.Config{Secret: "s", VerifyURL: a.URL + "/a"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Verify(context.Background(), "tok", ""); err != nil || a.last(t).Path != "/a" {
		t.Fatalf("Config.VerifyURL ignored: %v", err)
	}

	c, err = captcha.New(captcha.Config{Secret: "s", VerifyURL: a.URL + "/a"}, captcha.WithVerifyURL(b.URL+"/b"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Verify(context.Background(), "tok", ""); err != nil || b.last(t).Path != "/b" {
		t.Fatalf("WithVerifyURL must win: %v", err)
	}
}

func TestRejectedCodes(t *testing.T) {
	tests := []struct {
		name         string
		body         string
		status       int
		wantCodes    []captcha.ErrorCode
		wantVisitor  bool
		wantPermanet bool
	}{
		{"invalid response", `{"success":false,"error-codes":["invalid-input-response"]}`, 200, []captcha.ErrorCode{captcha.CodeInvalidInputResponse}, true, true},
		{"missing response", `{"success":false,"error-codes":["missing-input-response"]}`, 200, []captcha.ErrorCode{captcha.CodeMissingInputResponse}, true, true},
		{"duplicate", `{"success":false,"error-codes":["timeout-or-duplicate"]}`, 200, []captcha.ErrorCode{captcha.CodeTimeoutOrDuplicate}, true, true},
		{"hcaptcha expired", `{"success":false,"error-codes":["expired-input-response"]}`, 200, []captcha.ErrorCode{captcha.CodeExpiredInputResponse}, true, true},
		{"hcaptcha already seen", `{"success":false,"error-codes":["already-seen-response"]}`, 200, []captcha.ErrorCode{captcha.CodeAlreadySeenResponse}, true, true},
		{"no codes", `{"success":false}`, 200, []captcha.ErrorCode{}, true, true},
		{"unknown code", `{"success":false,"error-codes":["brand-new-code"]}`, 200, []captcha.ErrorCode{"brand-new-code"}, true, true},
		{"bad secret", `{"success":false,"error-codes":["invalid-input-secret"]}`, 200, []captcha.ErrorCode{captcha.CodeInvalidInputSecret}, false, true},
		{"missing secret", `{"success":false,"error-codes":["missing-input-secret"]}`, 200, []captcha.ErrorCode{captcha.CodeMissingInputSecret}, false, true},
		{"bad request", `{"success":false,"error-codes":["bad-request"]}`, 400, []captcha.ErrorCode{captcha.CodeBadRequest}, false, true},
		{"dummy passcode", `{"success":false,"error-codes":["not-using-dummy-passcode"]}`, 200, []captcha.ErrorCode{captcha.CodeNotUsingDummyPasscode}, false, true},
		{"sitekey mismatch", `{"success":false,"error-codes":["sitekey-secret-mismatch"]}`, 200, []captcha.ErrorCode{captcha.CodeSitekeySecretMismatch}, false, true},
		{"internal error", `{"success":false,"error-codes":["internal-error"]}`, 200, []captcha.ErrorCode{captcha.CodeInternalError}, false, false},
		{"mixed visitor and config", `{"success":false,"error-codes":["invalid-input-response","invalid-input-secret"]}`, 200, []captcha.ErrorCode{captcha.CodeInvalidInputResponse, captcha.CodeInvalidInputSecret}, false, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFake(t, tt.status, tt.body)
			c := newClient(t, captcha.Config{}, f)

			_, err := c.Verify(context.Background(), "tok", "")
			var api *captcha.APIError
			if !errors.As(err, &api) || !errors.Is(err, captcha.ErrRejected) {
				t.Fatalf("err = %v, want *APIError", err)
			}
			if fmt.Sprint(api.Codes) != fmt.Sprint(tt.wantCodes) || api.HTTPStatus != tt.status {
				t.Errorf("codes = %v status %d", api.Codes, api.HTTPStatus)
			}
			if got := captcha.IsVerificationFailure(err); got != tt.wantVisitor {
				t.Errorf("IsVerificationFailure = %v, want %v", got, tt.wantVisitor)
			}
			if p, ok := err.(interface{ Permanent() bool }); !ok || p.Permanent() != tt.wantPermanet {
				t.Errorf("Permanent mismatch for %v", err)
			}
			if strings.Contains(err.Error(), "secret-key") {
				t.Error("the error leaks the secret")
			}
		})
	}
}

func TestErrorCodeHelpers(t *testing.T) {
	if captcha.CodeBadRequest.String() != "bad-request" {
		t.Error("String")
	}
	if captcha.CodeInvalidInputResponse.IsConfigurationError() || !captcha.CodeInvalidInputSecret.IsConfigurationError() {
		t.Error("IsConfigurationError")
	}
	api := &captcha.APIError{Codes: []captcha.ErrorCode{captcha.CodeInternalError}}
	if !api.Has(captcha.CodeInternalError) || api.Has(captcha.CodeBadRequest) || api.IsConfigurationError() {
		t.Error("Has / IsConfigurationError")
	}
	if !strings.Contains(api.Error(), "internal-error") || !strings.Contains((&captcha.APIError{}).Error(), "no error codes") {
		t.Errorf("Error text: %q", api.Error())
	}
}

func TestScore(t *testing.T) {
	tests := []struct {
		name      string
		cfg       captcha.Config
		check     captcha.Check
		body      string
		wantErr   error
		threshold float64
	}{
		{"above default threshold", captcha.Config{Driver: captcha.DriverRecaptchaV3}, captcha.Check{}, `{"success":true,"score":0.5}`, nil, 0},
		{"below default threshold", captcha.Config{Driver: captcha.DriverRecaptchaV3}, captcha.Check{}, `{"success":true,"score":0.3}`, captcha.ErrLowScore, 0.5},
		{"configured threshold", captcha.Config{Driver: captcha.DriverRecaptchaV3, ScoreThreshold: 0.7}, captcha.Check{}, `{"success":true,"score":0.6}`, captcha.ErrLowScore, 0.7},
		{"per call threshold wins", captcha.Config{Driver: captcha.DriverRecaptchaV3, ScoreThreshold: 0.7}, captcha.Check{MinScore: 0.2}, `{"success":true,"score":0.3}`, nil, 0},
		{"per call stricter", captcha.Config{Driver: captcha.DriverRecaptchaV3}, captcha.Check{MinScore: 0.95}, `{"success":true,"score":0.9}`, captcha.ErrLowScore, 0.95},
		{"missing score", captcha.Config{Driver: captcha.DriverRecaptchaV3}, captcha.Check{}, `{"success":true}`, captcha.ErrMissingScore, 0},
		{"v2 ignores the score", captcha.Config{Driver: captcha.DriverRecaptcha}, captcha.Check{}, `{"success":true,"score":0.1}`, nil, 0},
		{"turnstile ignores the score", captcha.Config{Driver: captcha.DriverTurnstile}, captcha.Check{}, `{"success":true}`, nil, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFake(t, 200, tt.body)
			c := newClient(t, tt.cfg, f)
			tt.check.Token = "tok"

			_, err := c.Check(context.Background(), tt.check)
			if tt.wantErr == nil {
				if err != nil {
					t.Fatal(err)
				}

				return
			}
			if !errors.Is(err, tt.wantErr) || !captcha.IsVerificationFailure(err) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			var se *captcha.ScoreError
			if errors.As(err, &se) && se.Threshold != tt.threshold {
				t.Errorf("threshold = %v, want %v", se.Threshold, tt.threshold)
			}
		})
	}
}

func TestActionAndHostname(t *testing.T) {
	tests := []struct {
		name    string
		cfg     captcha.Config
		check   captcha.Check
		body    string
		wantErr error
	}{
		{"action matches", captcha.Config{Driver: captcha.DriverRecaptchaV3, ExpectedAction: "login"}, captcha.Check{}, `{"success":true,"score":1,"action":"login"}`, nil},
		{"action differs", captcha.Config{Driver: captcha.DriverRecaptchaV3, ExpectedAction: "login"}, captcha.Check{}, `{"success":true,"score":1,"action":"signup"}`, captcha.ErrActionMismatch},
		{"action missing in answer", captcha.Config{Driver: captcha.DriverTurnstile, ExpectedAction: "login"}, captcha.Check{}, `{"success":true}`, captcha.ErrActionMismatch},
		{"per call action wins", captcha.Config{Driver: captcha.DriverTurnstile, ExpectedAction: "login"}, captcha.Check{Action: "signup"}, `{"success":true,"action":"signup"}`, nil},
		{"v2 does not check the action", captcha.Config{Driver: captcha.DriverRecaptcha, ExpectedAction: "login"}, captcha.Check{}, `{"success":true}`, nil},
		{"hcaptcha does not check the action", captcha.Config{Driver: captcha.DriverHCaptcha}, captcha.Check{Action: "x"}, `{"success":true}`, nil},
		{"hostname matches ignoring case and dot", captcha.Config{Hostname: "Example.com."}, captcha.Check{}, `{"success":true,"hostname":"example.com"}`, nil},
		{"hostname differs", captcha.Config{Hostname: "example.com"}, captcha.Check{}, `{"success":true,"hostname":"evil.test"}`, captcha.ErrHostnameMismatch},
		{"hostname missing in answer", captcha.Config{Hostname: "example.com"}, captcha.Check{}, `{"success":true}`, captcha.ErrHostnameMismatch},
		{"per call hostname wins", captcha.Config{Hostname: "example.com"}, captcha.Check{Hostname: "other.test"}, `{"success":true,"hostname":"other.test"}`, nil},
		{"no expectation", captcha.Config{}, captcha.Check{}, `{"success":true,"hostname":"anything"}`, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFake(t, 200, tt.body)
			c := newClient(t, tt.cfg, f)
			tt.check.Token = "tok"

			_, err := c.Check(context.Background(), tt.check)
			if tt.wantErr == nil {
				if err != nil {
					t.Fatal(err)
				}

				return
			}
			if !errors.Is(err, tt.wantErr) || !captcha.IsVerificationFailure(err) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			var me *captcha.MismatchError
			if !errors.As(err, &me) {
				t.Fatalf("not a *MismatchError: %T", err)
			}
			// A mismatch of one field must not match the other sentinel.
			other := captcha.ErrHostnameMismatch
			if tt.wantErr == captcha.ErrHostnameMismatch {
				other = captcha.ErrActionMismatch
			}
			if errors.Is(err, other) {
				t.Errorf("%v also matches %v", err, other)
			}
		})
	}
}

func TestHostnameAllowList(t *testing.T) {
	body := func(host string) string { return `{"success":true,"hostname":"` + host + `"}` }
	tests := []struct {
		name         string
		cfg          captcha.Config
		check        captcha.Check
		host         string
		wantExpected string // empty: must pass
	}{
		{"in the list", captcha.Config{Hostnames: []string{"a.test", "b.test"}}, captcha.Check{}, "b.test", ""},
		{"not in the list", captcha.Config{Hostnames: []string{"a.test", "b.test"}}, captcha.Check{}, "c.test", "a.test, b.test"},
		{"look-alike host", captcha.Config{Hostnames: []string{"example.com"}}, captcha.Check{}, "notexample.com", "example.com"},
		{"subdomain is not a match", captcha.Config{Hostnames: []string{"example.com"}}, captcha.Check{}, "www.example.com", "example.com"},
		{"case and trailing dot", captcha.Config{Hostnames: []string{"Example.COM."}}, captcha.Check{}, "example.com", ""},
		{"single and list combine (single)", captcha.Config{Hostname: "a.test", Hostnames: []string{"b.test"}}, captcha.Check{}, "a.test", ""},
		{"single and list combine (list)", captcha.Config{Hostname: "a.test", Hostnames: []string{"b.test"}}, captcha.Check{}, "b.test", ""},
		{"single and list combine (neither)", captcha.Config{Hostname: "a.test", Hostnames: []string{"b.test"}}, captcha.Check{}, "c.test", "a.test, b.test"},
		{"single value keeps the old text", captcha.Config{Hostname: "a.test"}, captcha.Check{}, "c.test", "a.test"},
		{"blank entries are dropped", captcha.Config{Hostname: " ", Hostnames: []string{"", "  ", " a.test "}}, captcha.Check{}, "a.test", ""},
		{"only blank entries: no check", captcha.Config{Hostname: " ", Hostnames: []string{"", "\t"}}, captcha.Check{}, "anything", ""},
		{"nothing configured: no check", captcha.Config{}, captcha.Check{}, "anything", ""},
		{"call list replaces the config", captcha.Config{Hostname: "a.test", Hostnames: []string{"b.test"}}, captcha.Check{Hostnames: []string{"c.test"}}, "c.test", ""},
		{"call list drops the config entries", captcha.Config{Hostname: "a.test", Hostnames: []string{"b.test"}}, captcha.Check{Hostnames: []string{"c.test"}}, "a.test", "c.test"},
		{"call single replaces the config list", captcha.Config{Hostnames: []string{"a.test"}}, captcha.Check{Hostname: "c.test"}, "c.test", ""},
		{"call single and list combine", captcha.Config{Hostnames: []string{"a.test"}}, captcha.Check{Hostname: "c.test", Hostnames: []string{"d.test"}}, "d.test", ""},
		{"blank call values fall back to the config", captcha.Config{Hostnames: []string{"a.test"}}, captcha.Check{Hostname: " ", Hostnames: []string{""}}, "b.test", "a.test"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFake(t, 200, body(tt.host))
			c := newClient(t, tt.cfg, f)
			tt.check.Token = "tok"

			_, err := c.Check(context.Background(), tt.check)
			if tt.wantExpected == "" {
				if err != nil {
					t.Fatal(err)
				}

				return
			}
			var me *captcha.MismatchError
			if !errors.As(err, &me) || !errors.Is(err, captcha.ErrHostnameMismatch) || !captcha.IsVerificationFailure(err) {
				t.Fatalf("err = %v, want a hostname mismatch", err)
			}
			if me.Expected != tt.wantExpected || me.Actual != tt.host {
				t.Errorf("Expected = %q, Actual = %q", me.Expected, me.Actual)
			}
		})
	}
}

func TestHostnameAllowListWithoutHostnameInAnswer(t *testing.T) {
	f := newFake(t, 200, `{"success":true}`)
	c := newClient(t, captcha.Config{Hostnames: []string{"a.test", "b.test"}}, f)

	_, err := c.Verify(context.Background(), "tok", "")
	if !errors.Is(err, captcha.ErrHostnameMismatch) {
		t.Fatalf("err = %v", err)
	}
}

func TestConfigHostnamesAreCopied(t *testing.T) {
	list := []string{"a.test"}
	f := newFake(t, 200, `{"success":true,"hostname":"a.test"}`)
	c := newClient(t, captcha.Config{Hostnames: list}, f)

	list[0] = "evil.test"
	if _, err := c.Verify(context.Background(), "tok", ""); err != nil {
		t.Fatalf("changing the caller's slice must not change the client: %v", err)
	}
}

func TestOnlyHTTP200IsAcceptedAsSuccess(t *testing.T) {
	tests := []struct {
		status  int
		body    string
		wantErr error // nil: accepted
	}{
		{200, `{"success":true}`, nil},
		{201, `{"success":true}`, captcha.ErrInvalidResponse},
		{202, `{"success":true}`, captcha.ErrInvalidResponse},
		{204, `{"success":true}`, captcha.ErrInvalidResponse},
		{206, `{"success":true}`, captcha.ErrInvalidResponse},
		{302, `{"success":true}`, captcha.ErrInvalidResponse},
		{201, `{"success":false,"error-codes":["invalid-input-response"]}`, captcha.ErrRejected},
		{400, `{"success":false,"error-codes":["bad-request"]}`, captcha.ErrRejected},
	}
	for _, tt := range tests {
		t.Run(fmt.Sprintf("%d %s", tt.status, tt.body), func(t *testing.T) {
			f := newFake(t, tt.status, tt.body)
			c := newClient(t, captcha.Config{}, f)

			_, err := c.Verify(context.Background(), "tok", "")
			if tt.wantErr == nil {
				if err != nil {
					t.Fatal(err)
				}

				return
			}
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			if errors.Is(tt.wantErr, captcha.ErrInvalidResponse) {
				// A 204 has no body, so it is rejected for that reason first.
				if (tt.status != 204 && !strings.Contains(err.Error(), "expected HTTP 200")) || captcha.IsVerificationFailure(err) {
					t.Errorf("err = %v (a broken provider must not blame the visitor)", err)
				}
			}
		})
	}
}

func TestMissingToken(t *testing.T) {
	f := newFake(t, 200, `{"success":true}`)
	c := newClient(t, captcha.Config{}, f)

	for _, token := range []string{"", "   ", "\n\t"} {
		_, err := c.Verify(context.Background(), token, "")
		if !errors.Is(err, captcha.ErrMissingToken) || !captcha.IsVerificationFailure(err) {
			t.Errorf("token %q: err = %v", token, err)
		}
	}
	if f.count() != 0 {
		t.Error("an empty token must not reach the provider")
	}
}

func TestInvalidResponses(t *testing.T) {
	tests := []struct {
		name   string
		status int
		body   string
	}{
		{"not JSON", 200, `<html>nope</html>`},
		{"empty body", 200, ``},
		{"server error page", 502, `Bad Gateway`},
		{"success true on an error status", 500, `{"success":true}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFake(t, tt.status, tt.body)
			c := newClient(t, captcha.Config{}, f)

			_, err := c.Verify(context.Background(), "tok", "")
			if !errors.Is(err, captcha.ErrInvalidResponse) {
				t.Fatalf("err = %v", err)
			}
			if captcha.IsVerificationFailure(err) {
				t.Error("a broken provider must not blame the visitor")
			}
			if p, ok := err.(interface{ Permanent() bool }); ok && p.Permanent() {
				t.Error("an invalid response is transient")
			}
		})
	}
}

func TestTimeout(t *testing.T) {
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-time.After(2 * time.Second):
		case <-r.Context().Done():
		}
	}))
	t.Cleanup(slow.Close)

	c := newClient(t, captcha.Config{Timeout: 50 * time.Millisecond}, nil, captcha.WithVerifyURL(slow.URL))
	_, err := c.Verify(context.Background(), "tok", "")
	if !errors.Is(err, captcha.ErrTimeout) || captcha.IsVerificationFailure(err) {
		t.Fatalf("err = %v", err)
	}
	if strings.Contains(err.Error(), slow.URL) {
		t.Errorf("the error leaks the URL: %v", err)
	}
}

func TestContextCancellation(t *testing.T) {
	f := newFake(t, 200, `{"success":true}`)
	c := newClient(t, captcha.Config{}, f)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := c.Verify(ctx, "tok", "")
	if !errors.Is(err, context.Canceled) || captcha.IsVerificationFailure(err) {
		t.Fatalf("err = %v", err)
	}
	if f.count() != 0 {
		t.Error("a cancelled context must not reach the provider")
	}

	ctx, cancel = context.WithTimeout(context.Background(), time.Nanosecond)
	defer cancel()
	time.Sleep(time.Millisecond)
	if _, err := c.Verify(ctx, "tok", ""); !errors.Is(err, captcha.ErrTimeout) || !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("deadline err = %v", err)
	}
}

func TestTransportFailure(t *testing.T) {
	dead := httptest.NewServer(http.NotFoundHandler())
	url := dead.URL
	dead.Close()

	c := newClient(t, captcha.Config{}, nil, captcha.WithVerifyURL(url))
	_, err := c.Verify(context.Background(), "tok", "")
	if err == nil || captcha.IsVerificationFailure(err) || errors.Is(err, captcha.ErrInvalidResponse) {
		t.Fatalf("err = %v", err)
	}
	if strings.Contains(err.Error(), url) || strings.Contains(err.Error(), "secret-key") {
		t.Errorf("the error leaks the URL or secret: %v", err)
	}
}

func TestWithHTTPClient(t *testing.T) {
	var used bool
	rt := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		used = true

		return &http.Response{StatusCode: 200, Body: nopBody(`{"success":true}`), Header: http.Header{}}, nil
	})
	c := newClient(t, captcha.Config{}, nil, captcha.WithHTTPClient(&http.Client{Transport: rt}))
	if _, err := c.Verify(context.Background(), "tok", ""); err != nil || !used {
		t.Fatalf("custom client not used: %v", err)
	}
}

func TestWithLoggerNeverLogsTokenOrSecret(t *testing.T) {
	f := newFake(t, 200, `{"success":false,"error-codes":["invalid-input-response"]}`)
	var buf bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug}))
	c := newClient(t, captcha.Config{}, f, captcha.WithLogger(logger))

	_, _ = c.Verify(context.Background(), "super-secret-token", "")
	out := buf.String()
	if !strings.Contains(out, "invalid-input-response") || strings.Contains(out, "super-secret-token") || strings.Contains(out, "secret-key") {
		t.Errorf("log = %q", out)
	}
}

func TestConcurrentUse(t *testing.T) {
	f := newFake(t, 200, `{"success":true}`)
	c := newClient(t, captcha.Config{}, f)

	done := make(chan error, 20)
	for range 20 {
		go func() {
			_, err := c.Verify(context.Background(), "tok", "198.51.100.1")
			done <- err
		}()
	}
	for range 20 {
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

type body struct{ *strings.Reader }

func (body) Close() error { return nil }

func nopBody(s string) body { return body{strings.NewReader(s)} }
