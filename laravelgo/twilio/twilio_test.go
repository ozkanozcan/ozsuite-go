package twilio_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"
	"go.laravel.com/notification"
	"go.laravel.com/notificationtest"

	"github.com/ozkanozcan/ozsuite-go/laravelgo/twilio"
)

const (
	accountSID = "ACaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	authToken  = "test-auth-token"
	// tokenAuth is base64(accountSID + ":" + authToken).
	tokenAuth = "Basic QUNhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYTp0ZXN0LWF1dGgtdG9rZW4="
)

type request struct {
	Method string
	Path   string
	Auth   string
	Form   url.Values
}

type fakeTwilio struct {
	*httptest.Server
	mu       sync.Mutex
	requests []request
}

func newFake(t *testing.T, status int, response string) *fakeTwilio {
	t.Helper()

	f := &fakeTwilio{}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		form, _ := url.ParseQuery(string(raw))

		f.mu.Lock()
		f.requests = append(f.requests, request{Method: r.Method, Path: r.URL.Path, Auth: r.Header.Get("Authorization"), Form: form})
		f.mu.Unlock()

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, response)
	}))
	t.Cleanup(f.Close)

	return f
}

func (f *fakeTwilio) all() []request {
	f.mu.Lock()
	defer f.mu.Unlock()

	return append([]request(nil), f.requests...)
}

func env(f *fakeTwilio, extra map[string]string) map[string]string {
	vars := map[string]string{
		"TWILIO_ACCOUNT_SID": accountSID,
		"TWILIO_AUTH_TOKEN":  authToken,
		"TWILIO_FROM":        "+15550001111",
		"TWILIO_API_URL":     f.URL,
	}
	for k, v := range extra {
		vars[k] = v
	}

	return vars
}

func envFor(vars map[string]string) *config.Env { return config.NewEnv(vars) }

func app(t *testing.T, vars map[string]string, configure ...func(*twilio.Config)) *laraveltest.Client {
	t.Helper()

	return laraveltest.New(t, laravel.Options{Packages: []laravel.Package{twilio.New(configure...)}}, laraveltest.Env(vars))
}

type user struct {
	Name  string
	Phone string
}

func (u *user) TwilioNumber() string { return u.Phone }

// accountApproved sends one text message, optionally with its own recipient.
type accountApproved struct {
	Service string
	To      string
}

func (n accountApproved) Messages(context.Context, *user) (notification.Messages, error) {
	return notification.Messages{Channels: []any{twilio.Message{
		Body: "Your " + n.Service + " account was approved!", To: n.To,
	}}}, nil
}

// pickup places a call.
type pickup struct{}

func (pickup) Messages(context.Context, *user) (notification.Messages, error) {
	return notification.Messages{Channels: []any{twilio.Say("Your order is ready")}}, nil
}

// both sends a text and places a call.
type both struct{}

func (both) Messages(context.Context, *user) (notification.Messages, error) {
	return notification.Messages{Channels: []any{
		twilio.Message{Body: "text"}, twilio.CallMessage{URL: "https://example.com/twiml"},
	}}, nil
}

type emptyText struct{}

func (emptyText) Messages(context.Context, *user) (notification.Messages, error) {
	return notification.Messages{Channels: []any{twilio.Message{}}}, nil
}

const created = `{"sid":"SM1","status":"queued"}`

func TestRegisterReadsTheEnvironment(t *testing.T) {
	f := newFake(t, 201, created)
	client := app(t, env(f, map[string]string{
		"TWILIO_ALPHA_SENDER": "ACME", "TWILIO_SMS_SERVICE_SID": "MG1", "TWILIO_SHORTEN_URLS": "true",
		"TWILIO_DEBUG_TO": "+15559990000", "TWILIO_TIMEOUT": "5", "TWILIO_CONNECT_TIMEOUT": "2", "TWILIO_LOGGING": "true",
	}))

	nc := twilio.From(client.Context())
	cfg := nc.Config()
	if cfg.AccountSID != accountSID || cfg.From != "+15550001111" || cfg.AlphanumericSender != "ACME" ||
		cfg.MessagingServiceSID != "MG1" || !cfg.ShortenURLs || cfg.DebugTo != "+15559990000" ||
		cfg.Timeout.Seconds() != 5 || cfg.ConnectTimeout.Seconds() != 2 {
		t.Errorf("config = %v", cfg)
	}

	// TWILIO_API_URL reaches the fake server, so the base URL setting works end to end.
	res, err := nc.Send(client.Context(), twilio.Message{To: "+15558675309", Body: "hi"})
	if err != nil || res.SID != "SM1" {
		t.Fatalf("res %+v, err %v", res, err)
	}
	req := f.all()[0]
	if req.Path != "/2010-04-01/Accounts/"+accountSID+"/Messages.json" || req.Auth != tokenAuth {
		t.Errorf("request = %+v", req)
	}
	if req.Form.Get("To") != "+15559990000" || req.Form.Get("MessagingServiceSid") != "MG1" || req.Form.Get("ShortenUrls") != "true" {
		t.Errorf("form = %v", req.Form)
	}
}

func TestRegisterDefaults(t *testing.T) {
	f := newFake(t, 201, created)
	client := app(t, env(f, nil))

	pkg := laravel.ServicesOf[*twilio.Package](client.Context())
	cfg := pkg.Config()
	if !cfg.Enabled || cfg.IgnoreAllErrors || cfg.Timeout.Seconds() != 30 || cfg.ConnectTimeout.Seconds() != 10 {
		t.Errorf("defaults = %+v", cfg)
	}
	if got := cfg.IgnoredErrorCodes; len(got) != 4 || got[0] != 21608 || got[1] != 21211 || got[2] != 21614 || got[3] != 21408 {
		t.Errorf("ignored codes = %v", got)
	}
}

func TestRegisterAPIKeyCredentials(t *testing.T) {
	f := newFake(t, 201, created)
	client := app(t, map[string]string{
		"TWILIO_ACCOUNT_SID": accountSID, "TWILIO_USERNAME": "SKbbbb", "TWILIO_PASSWORD": "key-secret",
		"TWILIO_FROM": "+1555", "TWILIO_API_URL": f.URL,
	})

	if _, err := twilio.From(client.Context()).Send(client.Context(), twilio.Message{To: "+1666", Body: "x"}); err != nil {
		t.Fatal(err)
	}
	if got := f.all()[0].Auth; got != "Basic U0tiYmJiOmtleS1zZWNyZXQ=" {
		t.Errorf("auth = %q", got)
	}
}

func TestRegisterFailsWithoutCredentials(t *testing.T) {
	for name, vars := range map[string]map[string]string{
		"nothing":      {},
		"no token":     {"TWILIO_ACCOUNT_SID": accountSID},
		"no sid":       {"TWILIO_AUTH_TOKEN": authToken},
		"half api key": {"TWILIO_ACCOUNT_SID": accountSID, "TWILIO_USERNAME": "SK1"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := laravel.New(laravel.Options{
				Packages: []laravel.Package{twilio.New()},
				Env:      envFor(vars),
			})
			if err == nil {
				t.Fatal("expected the application to refuse to start")
			}
			for _, want := range []string{"TWILIO_ACCOUNT_SID", "TWILIO_AUTH_TOKEN"} {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error %q does not mention %s", err, want)
				}
			}
			if !errors.Is(err, twilio.ErrMissingCredentials) || !errors.Is(err, twilio.ErrInvalidConfig) {
				t.Errorf("error does not wrap the core sentinels: %v", err)
			}
		})
	}
}

func TestRegisterRejectsAnInvalidIgnoredCodeList(t *testing.T) {
	f := newFake(t, 201, created)
	_, err := laravel.New(laravel.Options{
		Packages: []laravel.Package{twilio.New()},
		Env:      envFor(env(f, map[string]string{"TWILIO_IGNORED_ERROR_CODES": "21608,abc"})),
	})
	if err == nil || !strings.Contains(err.Error(), "TWILIO_IGNORED_ERROR_CODES") {
		t.Errorf("error = %v, want a message naming TWILIO_IGNORED_ERROR_CODES", err)
	}
}

func TestIgnoredErrorCodeListParsing(t *testing.T) {
	f := newFake(t, 201, created)

	client := app(t, env(f, map[string]string{"TWILIO_IGNORED_ERROR_CODES": " 30007 , 21610 "}))
	got := laravel.ServicesOf[*twilio.Package](client.Context()).Config()
	if len(got.IgnoredErrorCodes) != 2 || got.IgnoredErrorCodes[0] != 30007 || got.IgnoredErrorCodes[1] != 21610 || got.IgnoreAllErrors {
		t.Errorf("config = %+v", got)
	}

	client = app(t, env(f, map[string]string{"TWILIO_IGNORED_ERROR_CODES": "*"}))
	if !laravel.ServicesOf[*twilio.Package](client.Context()).Config().IgnoreAllErrors {
		t.Error("* must ignore every error")
	}
}

func TestConfigureFunctionsOverrideTheEnvironment(t *testing.T) {
	f := newFake(t, 201, created)
	other := newFake(t, 201, created)

	client := app(t, env(f, nil), func(c *twilio.Config) {
		c.From = "+15551112222"
		c.BaseURL = other.URL
	}, func(c *twilio.Config) { c.ShortenURLs = true })

	if _, err := twilio.From(client.Context()).Send(client.Context(), twilio.Message{To: "+1666", Body: "hi"}); err != nil {
		t.Fatal(err)
	}
	if len(f.all()) != 0 || len(other.all()) != 1 {
		t.Fatalf("base URL override ignored: env server %d, override server %d", len(f.all()), len(other.all()))
	}
	if form := other.all()[0].Form; form.Get("From") != "+15551112222" || form.Get("ShortenUrls") != "true" {
		t.Errorf("form = %v", form)
	}
}

func TestConfigureCanSupplyCredentials(t *testing.T) {
	f := newFake(t, 201, created)
	client := app(t, map[string]string{"TWILIO_API_URL": f.URL}, func(c *twilio.Config) {
		c.AccountSID, c.AuthToken, c.From = accountSID, authToken, "+1555"
	})

	if _, err := twilio.From(client.Context()).Send(client.Context(), twilio.Message{To: "+1666", Body: "hi"}); err != nil {
		t.Fatal(err)
	}
}

func TestRegisterIsRepeatable(t *testing.T) {
	f := newFake(t, 201, created)
	pkg := twilio.New()

	for range 2 {
		client := laraveltest.New(t, laravel.Options{Packages: []laravel.Package{pkg}}, laraveltest.Env(env(f, nil)))
		if twilio.From(client.Context()) == nil || pkg.Client() == nil {
			t.Fatal("no client after Register")
		}
	}
}

func TestChannelSendsToTheNotifiable(t *testing.T) {
	f := newFake(t, 201, created)
	client := app(t, env(f, nil))

	err := notification.Send(client.Context(), accountApproved{Service: "Acme"}, &user{Name: "Ada", Phone: "+15558675309"})
	if err != nil {
		t.Fatal(err)
	}

	reqs := f.all()
	if len(reqs) != 1 {
		t.Fatalf("%d requests, want 1", len(reqs))
	}
	if reqs[0].Auth != tokenAuth || reqs[0].Method != http.MethodPost || reqs[0].Path != "/2010-04-01/Accounts/"+accountSID+"/Messages.json" {
		t.Errorf("request = %+v", reqs[0])
	}
	want := map[string]string{"To": "+15558675309", "From": "+15550001111", "Body": "Your Acme account was approved!"}
	for k, v := range want {
		if reqs[0].Form.Get(k) != v {
			t.Errorf("form[%s] = %q, want %q", k, reqs[0].Form.Get(k), v)
		}
	}
}

func TestChannelMessageNumberWinsOverTheRoute(t *testing.T) {
	f := newFake(t, 201, created)
	client := app(t, env(f, nil))

	if err := notification.Send(client.Context(), accountApproved{Service: "Acme", To: "+15557770000"}, &user{Phone: "+15558675309"}); err != nil {
		t.Fatal(err)
	}
	if to := f.all()[0].Form.Get("To"); to != "+15557770000" {
		t.Errorf("To = %q, want the message's own number", to)
	}
}

func TestChannelSkipsANotifiableWithoutANumber(t *testing.T) {
	f := newFake(t, 201, created)
	client := app(t, env(f, nil))

	if err := notification.Send(client.Context(), accountApproved{Service: "Acme"}, &user{Name: "no phone"}); err != nil {
		t.Fatal(err)
	}
	if err := notification.Send(client.Context(), pickup{}, &user{Name: "no phone"}); err != nil {
		t.Fatal(err)
	}
	if n := len(f.all()); n != 0 {
		t.Errorf("%d requests for a notifiable without a number", n)
	}
}

func TestChannelPlacesCalls(t *testing.T) {
	f := newFake(t, 201, `{"sid":"CA1","status":"queued"}`)
	client := app(t, env(f, nil))

	if err := notification.Send(client.Context(), pickup{}, &user{Phone: "+15558675309"}); err != nil {
		t.Fatal(err)
	}
	reqs := f.all()
	if len(reqs) != 1 || reqs[0].Path != "/2010-04-01/Accounts/"+accountSID+"/Calls.json" {
		t.Fatalf("requests = %+v", reqs)
	}
	if reqs[0].Form.Get("To") != "+15558675309" || reqs[0].Form.Get("Twiml") != "<Response><Say>Your order is ready</Say></Response>" {
		t.Errorf("form = %v", reqs[0].Form)
	}
}

func TestChannelsRouteByMessageType(t *testing.T) {
	f := newFake(t, 201, created)
	client := app(t, env(f, nil))

	if err := notification.Send(client.Context(), both{}, &user{Phone: "+15558675309"}); err != nil {
		t.Fatal(err)
	}
	paths := map[string]int{}
	for _, r := range f.all() {
		paths[r.Path]++
	}
	if paths["/2010-04-01/Accounts/"+accountSID+"/Messages.json"] != 1 || paths["/2010-04-01/Accounts/"+accountSID+"/Calls.json"] != 1 {
		t.Errorf("paths = %v", paths)
	}
}

func TestChannelRefusesAnInvalidMessageBeforeSending(t *testing.T) {
	f := newFake(t, 201, created)
	client := app(t, env(f, nil))

	err := notification.Send(client.Context(), emptyText{}, &user{Phone: "+15558675309"})
	if !errors.Is(err, twilio.ErrEmptyMessage) {
		t.Errorf("error = %v, want ErrEmptyMessage", err)
	}
	if len(f.all()) != 0 {
		t.Error("an invalid message reached Twilio")
	}
}

func TestChannelErrorsKeepTheirTypeAndPermanence(t *testing.T) {
	tests := []struct {
		name      string
		status    int
		body      string
		is        error
		permanent bool
	}{
		{"auth", 401, `{"code":20003,"message":"Authenticate","status":401}`, twilio.ErrAuth, true},
		{"opted out", 400, `{"code":21610,"message":"STOP","status":400}`, twilio.ErrOptedOut, true},
		{"rate limit", 429, `{"code":20429,"message":"slow down","status":429}`, twilio.ErrRateLimited, false},
		{"server", 500, `{"code":20500,"message":"down","status":500}`, &twilio.APIError{Code: 20500}, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := newFake(t, tc.status, tc.body)
			client := app(t, env(f, nil))

			err := notification.Send(client.Context(), accountApproved{Service: "Acme"}, &user{Phone: "+15558675309"})
			if !errors.Is(err, tc.is) {
				t.Fatalf("error = %v, want %v", err, tc.is)
			}
			var p interface{ Permanent() bool }
			if !errors.As(err, &p) || p.Permanent() != tc.permanent {
				t.Errorf("Permanent mismatch for %v (want %v)", err, tc.permanent)
			}
		})
	}
}

func TestIgnoredErrorCodesAreSwallowed(t *testing.T) {
	for _, code := range []string{"21608", "21211", "21614", "21408"} {
		f := newFake(t, 400, `{"code":`+code+`,"message":"m","status":400}`)
		client := app(t, env(f, nil))

		if err := notification.Send(client.Context(), accountApproved{Service: "Acme"}, &user{Phone: "+15558675309"}); err != nil {
			t.Errorf("code %s was not swallowed: %v", code, err)
		}
		if len(f.all()) != 1 {
			t.Errorf("code %s: %d requests", code, len(f.all()))
		}
	}

	// Calls are covered too.
	f := newFake(t, 400, `{"code":21211,"message":"m","status":400}`)
	client := app(t, env(f, nil))
	if err := notification.Send(client.Context(), pickup{}, &user{Phone: "+15558675309"}); err != nil {
		t.Errorf("call error not swallowed: %v", err)
	}
}

func TestNonIgnoredErrorCodesStillFail(t *testing.T) {
	f := newFake(t, 400, `{"code":21610,"message":"STOP","status":400}`)
	client := app(t, env(f, nil))

	if err := notification.Send(client.Context(), accountApproved{Service: "Acme"}, &user{Phone: "+15558675309"}); err == nil {
		t.Error("21610 is not in the default ignore list")
	}

	f = newFake(t, 400, `{"code":21610,"message":"STOP","status":400}`)
	client = app(t, env(f, map[string]string{"TWILIO_IGNORED_ERROR_CODES": "21610"}))
	if err := notification.Send(client.Context(), accountApproved{Service: "Acme"}, &user{Phone: "+15558675309"}); err != nil {
		t.Errorf("a configured code must be swallowed: %v", err)
	}

	f = newFake(t, 500, `{"code":20500,"message":"down","status":500}`)
	client = app(t, env(f, map[string]string{"TWILIO_IGNORED_ERROR_CODES": "*"}))
	if err := notification.Send(client.Context(), accountApproved{Service: "Acme"}, &user{Phone: "+15558675309"}); err != nil {
		t.Errorf("* must swallow every Twilio error: %v", err)
	}
}

func TestLocalErrorsAreNeverSwallowed(t *testing.T) {
	f := newFake(t, 201, created)
	client := app(t, env(f, map[string]string{"TWILIO_IGNORED_ERROR_CODES": "*", "TWILIO_FROM": ""}))

	err := notification.Send(client.Context(), accountApproved{Service: "Acme"}, &user{Phone: "+15558675309"})
	if !errors.Is(err, twilio.ErrMissingFrom) {
		t.Errorf("error = %v, want ErrMissingFrom", err)
	}
}

func TestDisabledIsANoOp(t *testing.T) {
	f := newFake(t, 201, created)
	client := app(t, env(f, map[string]string{"TWILIO_ENABLED": "false"}))

	if err := notification.Send(client.Context(), accountApproved{Service: "Acme"}, &user{Phone: "+15558675309"}); err != nil {
		t.Fatal(err)
	}
	if err := notification.Send(client.Context(), pickup{}, &user{Phone: "+15558675309"}); err != nil {
		t.Fatal(err)
	}
	if len(f.all()) != 0 {
		t.Error("a disabled package called Twilio")
	}
}

func TestDisabledDoesNotRequireCredentials(t *testing.T) {
	client := app(t, map[string]string{"TWILIO_ENABLED": "false"})

	if twilio.From(client.Context()) != nil {
		t.Error("expected a nil client without credentials")
	}
	if err := notification.Send(client.Context(), accountApproved{Service: "Acme"}, &user{Phone: "+15558675309"}); err != nil {
		t.Errorf("disabled channel failed: %v", err)
	}

	// A disabled package still refuses a malformed setting.
	_, err := laravel.New(laravel.Options{
		Packages: []laravel.Package{twilio.New()},
		Env:      envFor(map[string]string{"TWILIO_ENABLED": "false", "TWILIO_TIMEOUT": "10", "TWILIO_ACCOUNT_SID": accountSID, "TWILIO_AUTH_TOKEN": authToken, "TWILIO_PROXY": "::"}),
	})
	if !errors.Is(err, twilio.ErrInvalidConfig) {
		t.Errorf("error = %v, want ErrInvalidConfig", err)
	}
}

func TestFakeRecordsTheMessage(t *testing.T) {
	f := newFake(t, 201, created)
	client := app(t, env(f, nil))
	sent := notificationtest.New(client)
	u := &user{Phone: "+15558675309"}

	if err := notification.Send(client.Context(), accountApproved{Service: "Acme"}, u); err != nil {
		t.Fatal(err)
	}
	sent.AssertSentTo(u, func(s notificationtest.Sent[accountApproved]) bool {
		msg, ok := s.Message[twilio.Message]()

		return ok && strings.Contains(msg.Body, "Acme")
	})
	if len(f.all()) != 0 {
		t.Error("the notification fake must not call Twilio")
	}
}

func TestMessagesRoundTripThroughJSON(t *testing.T) {
	price := 0.5
	in := twilio.Message{Body: "Hi", To: "+1555", WhatsApp: true, MediaURLs: []string{"https://x/y.png"}, MaxPrice: &price}

	raw, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	var out twilio.Message
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	if out.Body != in.Body || out.To != in.To || !out.WhatsApp || len(out.MediaURLs) != 1 || out.MaxPrice == nil || *out.MaxPrice != 0.5 {
		t.Errorf("round trip: %+v", out)
	}
	if err := in.Validate(); err != nil {
		t.Error(err)
	}
}

func TestValidateRequest(t *testing.T) {
	f := newFake(t, 201, created)
	client := app(t, env(f, nil))
	pkg := laravel.ServicesOf[*twilio.Package](client.Context())

	const publicURL = "https://example.com/twilio/status"
	form := url.Values{"MessageSid": {"SM1"}, "MessageStatus": {"delivered"}}
	newRequest := func(sig string) *http.Request {
		r := httptest.NewRequest(http.MethodPost, "/twilio/status", strings.NewReader(form.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r.Header.Set(twilio.SignatureHeader, sig)

		return r
	}

	if err := pkg.ValidateRequest(newRequest(twilio.Signature(authToken, publicURL, form)), publicURL); err != nil {
		t.Errorf("valid webhook rejected: %v", err)
	}
	if err := pkg.ValidateRequest(newRequest("bad"), publicURL); !errors.Is(err, twilio.ErrInvalidSignature) {
		t.Errorf("error = %v, want ErrInvalidSignature", err)
	}
	if !twilio.ValidateSignature(authToken, publicURL, form, twilio.Signature(authToken, publicURL, form)) {
		t.Error("re-exported ValidateSignature failed")
	}

	// An API key secret cannot validate webhooks.
	keyApp := app(t, map[string]string{"TWILIO_ACCOUNT_SID": accountSID, "TWILIO_USERNAME": "SK1", "TWILIO_PASSWORD": "s", "TWILIO_API_URL": f.URL})
	keyPkg := laravel.ServicesOf[*twilio.Package](keyApp.Context())
	if err := keyPkg.ValidateRequest(newRequest("x"), publicURL); !errors.Is(err, twilio.ErrMissingCredentials) {
		t.Errorf("error = %v, want ErrMissingCredentials", err)
	}
}

var _ twilio.Notifiable = (*user)(nil)
