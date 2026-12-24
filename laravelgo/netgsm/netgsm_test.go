package netgsm_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"
	"go.laravel.com/notification"
	"go.laravel.com/notificationtest"

	"github.com/ozkanozcan/ozsuite-go/laravelgo/netgsm"
)

// basicAuth is base64("8500000000:secret-password").
const basicAuth = "Basic ODUwMDAwMDAwMDpzZWNyZXQtcGFzc3dvcmQ="

type request struct {
	Path   string
	Auth   string
	Body   map[string]any
	Header http.Header
}

type fakeNetGSM struct {
	*httptest.Server
	mu       sync.Mutex
	requests []request
}

func newFake(t *testing.T, response string) *fakeNetGSM {
	t.Helper()

	f := &fakeNetGSM{}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var body map[string]any
		_ = json.Unmarshal(raw, &body)

		f.mu.Lock()
		f.requests = append(f.requests, request{Path: r.URL.Path, Auth: r.Header.Get("Authorization"), Body: body})
		f.mu.Unlock()

		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, response)
	}))
	t.Cleanup(f.Close)

	return f
}

func (f *fakeNetGSM) all() []request {
	f.mu.Lock()
	defer f.mu.Unlock()

	return append([]request(nil), f.requests...)
}

func env(f *fakeNetGSM, extra map[string]string) map[string]string {
	vars := map[string]string{
		"NETGSM_USERCODE": "8500000000",
		"NETGSM_PASSWORD": "secret-password",
		"NETGSM_HEADER":   "MYBRAND",
		"NETGSM_API_URL":  f.URL,
	}
	for k, v := range extra {
		vars[k] = v
	}

	return vars
}

func envFor(vars map[string]string) *config.Env { return config.NewEnv(vars) }

func app(t *testing.T, vars map[string]string, configure ...func(*netgsm.Config)) *laraveltest.Client {
	t.Helper()

	return laraveltest.New(t, laravel.Options{Packages: []laravel.Package{netgsm.New(configure...)}}, laraveltest.Env(vars))
}

type user struct {
	Name  string
	Phone string
}

func (u *user) NetGSMNumber() string { return u.Phone }

// orderShipped sends one SMS, optionally with its own recipient.
type orderShipped struct {
	Number string
	To     string
}

func (n orderShipped) Messages(context.Context, *user) (notification.Messages, error) {
	return notification.Messages{Channels: []any{netgsm.Message{
		Text: n.Number + " numaralı siparişiniz yola çıktı.", To: n.To,
	}}}, nil
}

type emptySMS struct{}

func (emptySMS) Messages(context.Context, *user) (notification.Messages, error) {
	return notification.Messages{Channels: []any{netgsm.Message{}}}, nil
}

func TestRegisterReadsTheEnvironment(t *testing.T) {
	f := newFake(t, `{"code":"00","jobid":"42"}`)
	client := app(t, env(f, map[string]string{
		"NETGSM_ENCODING": "DEFAULT", "NETGSM_APPNAME": "shop", "NETGSM_IYS_FILTER": "11", "NETGSM_PARTNER_CODE": "P1",
		"NETGSM_TIMEOUT": "5", "NETGSM_CONNECT_TIMEOUT": "2", "NETGSM_LOGGING": "true",
	}))

	nc := netgsm.From(client.Context())
	cfg := nc.Config()
	if cfg.Usercode != "8500000000" || cfg.Header != "MYBRAND" || cfg.Encoding != netgsm.EncodingDefault ||
		cfg.AppName != "shop" || cfg.IYSFilter != "11" || cfg.PartnerCode != "P1" ||
		cfg.Timeout.Seconds() != 5 || cfg.ConnectTimeout.Seconds() != 2 {
		t.Errorf("config = %v", cfg)
	}

	// NETGSM_API_URL reaches the fake server, so the base URL setting works end to end.
	receipt, err := nc.Send(client.Context(), netgsm.Message{To: "0532 123 45 67", Text: "hi"})
	if err != nil || receipt.JobID != "42" {
		t.Fatalf("receipt %+v, err %v", receipt, err)
	}
	req := f.all()[0]
	if req.Path != "/sms/rest/v2/send" || req.Auth != basicAuth || req.Body["appname"] != "shop" || req.Body["iysfilter"] != "11" {
		t.Errorf("request = %+v", req)
	}
	if _, has := req.Body["encoding"]; has {
		t.Error("NETGSM_ENCODING=DEFAULT must omit the encoding field")
	}
}

func TestRegisterDefaults(t *testing.T) {
	f := newFake(t, `{"code":"00"}`)
	client := app(t, env(f, nil))

	cfg := netgsm.From(client.Context()).Config()
	if cfg.Encoding != netgsm.EncodingTurkish || cfg.Timeout.Seconds() != 30 || cfg.ConnectTimeout.Seconds() != 10 {
		t.Errorf("defaults = %v", cfg)
	}
}

func TestRegisterFailsWithoutCredentials(t *testing.T) {
	for name, vars := range map[string]map[string]string{
		"nothing":     {},
		"no password": {"NETGSM_USERCODE": "8500000000"},
		"no usercode": {"NETGSM_PASSWORD": "secret-password"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := laravel.New(laravel.Options{
				Packages: []laravel.Package{netgsm.New()},
				Env:      envFor(vars),
			})
			if err == nil {
				t.Fatal("expected the application to refuse to start")
			}
			for _, want := range []string{"NETGSM_USERCODE", "NETGSM_PASSWORD"} {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error %q does not mention %s", err, want)
				}
			}
			if !errors.Is(err, netgsm.ErrMissingCredentials) || !errors.Is(err, netgsm.ErrInvalidConfig) {
				t.Errorf("error does not wrap the core sentinels: %v", err)
			}
		})
	}
}

func TestConfigureFunctionsOverrideTheEnvironment(t *testing.T) {
	f := newFake(t, `{"code":"00"}`)
	other := newFake(t, `{"code":"00"}`)

	client := app(t, env(f, nil), func(c *netgsm.Config) {
		c.Header = "OTHER"
		c.BaseURL = other.URL
	}, func(c *netgsm.Config) { c.AppName = "second" })

	if _, err := netgsm.From(client.Context()).Send(client.Context(), netgsm.Message{To: "5321234567", Text: "hi"}); err != nil {
		t.Fatal(err)
	}
	if len(f.all()) != 0 || len(other.all()) != 1 {
		t.Fatalf("base URL override ignored: env server %d, override server %d", len(f.all()), len(other.all()))
	}
	if body := other.all()[0].Body; body["msgheader"] != "OTHER" || body["appname"] != "second" {
		t.Errorf("body = %v", body)
	}
}

func TestConfigureCanSupplyCredentials(t *testing.T) {
	f := newFake(t, `{"code":"00"}`)
	client := app(t, map[string]string{"NETGSM_API_URL": f.URL}, func(c *netgsm.Config) {
		c.Usercode, c.Password, c.Header = "8500000000", "secret-password", "MYBRAND"
	})

	if _, err := netgsm.From(client.Context()).Send(client.Context(), netgsm.Message{To: "5321234567", Text: "hi"}); err != nil {
		t.Fatal(err)
	}
}

func TestRegisterIsRepeatable(t *testing.T) {
	f := newFake(t, `{"code":"00"}`)
	pkg := netgsm.New()

	for range 2 {
		client := laraveltest.New(t, laravel.Options{Packages: []laravel.Package{pkg}}, laraveltest.Env(env(f, nil)))
		if netgsm.From(client.Context()) == nil || pkg.Client() == nil {
			t.Fatal("no client after Register")
		}
	}
}

func TestChannelSendsToTheNotifiable(t *testing.T) {
	f := newFake(t, `{"code":"00","jobid":"1"}`)
	client := app(t, env(f, nil))

	err := notification.Send(client.Context(), orderShipped{Number: "A-1042"}, &user{Name: "Ayşe", Phone: "0532 123 45 67"})
	if err != nil {
		t.Fatal(err)
	}

	reqs := f.all()
	if len(reqs) != 1 {
		t.Fatalf("%d requests, want 1", len(reqs))
	}
	if reqs[0].Auth != basicAuth || reqs[0].Path != "/sms/rest/v2/send" {
		t.Errorf("request = %+v", reqs[0])
	}
	want := []any{map[string]any{"msg": "A-1042 numaralı siparişiniz yola çıktı.", "no": "5321234567"}}
	got, _ := json.Marshal(reqs[0].Body["messages"])
	wantJSON, _ := json.Marshal(want)
	if string(got) != string(wantJSON) || reqs[0].Body["msgheader"] != "MYBRAND" || reqs[0].Body["encoding"] != "TR" {
		t.Errorf("body = %v", reqs[0].Body)
	}
}

func TestChannelMessageNumberWinsOverTheRoute(t *testing.T) {
	f := newFake(t, `{"code":"00"}`)
	client := app(t, env(f, nil))

	if err := notification.Send(client.Context(), orderShipped{Number: "B-7", To: "+90 544 123 45 67"}, &user{Phone: "05321234567"}); err != nil {
		t.Fatal(err)
	}
	msgs, _ := f.all()[0].Body["messages"].([]any)
	if no := msgs[0].(map[string]any)["no"]; no != "5441234567" {
		t.Errorf("no = %v, want the message's own number", no)
	}
}

func TestChannelSkipsANotifiableWithoutANumber(t *testing.T) {
	f := newFake(t, `{"code":"00"}`)
	client := app(t, env(f, nil))

	if err := notification.Send(client.Context(), orderShipped{Number: "C-1"}, &user{Name: "no phone"}); err != nil {
		t.Fatal(err)
	}
	if n := len(f.all()); n != 0 {
		t.Errorf("%d requests for a notifiable without a number", n)
	}
}

func TestChannelRefusesAnInvalidMessageBeforeSending(t *testing.T) {
	f := newFake(t, `{"code":"00"}`)
	client := app(t, env(f, nil))

	err := notification.Send(client.Context(), emptySMS{}, &user{Phone: "5321234567"})
	if !errors.Is(err, netgsm.ErrEmptyMessage) {
		t.Errorf("error = %v, want ErrEmptyMessage", err)
	}
	if len(f.all()) != 0 {
		t.Error("an invalid message reached NetGSM")
	}
}

func TestChannelErrorsKeepTheirTypeAndPermanence(t *testing.T) {
	tests := []struct {
		name      string
		response  string
		phone     string
		is        error
		permanent bool
	}{
		{"auth", `{"code":"30"}`, "5321234567", netgsm.ErrAuth, true},
		{"header", `{"code":"40"}`, "5321234567", netgsm.ErrInvalidHeader, true},
		{"rate limit", `{"code":"80"}`, "5321234567", netgsm.ErrRateLimited, false},
		{"system", `{"code":"100"}`, "5321234567", netgsm.ErrSystem, false},
		{"bad number", `{"code":"00"}`, "212 123 45 67", netgsm.ErrInvalidPhone, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := newFake(t, tc.response)
			client := app(t, env(f, nil))

			err := notification.Send(client.Context(), orderShipped{Number: "D-1"}, &user{Phone: tc.phone})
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

func TestFakeRecordsTheMessage(t *testing.T) {
	f := newFake(t, `{"code":"00"}`)
	client := app(t, env(f, nil))
	sent := notificationtest.New(client)
	u := &user{Phone: "5321234567"}

	if err := notification.Send(client.Context(), orderShipped{Number: "E-5"}, u); err != nil {
		t.Fatal(err)
	}
	sent.AssertSentTo(u, func(s notificationtest.Sent[orderShipped]) bool {
		msg, ok := s.Message[netgsm.Message]()

		return ok && strings.HasPrefix(msg.Text, "E-5")
	})
	if len(f.all()) != 0 {
		t.Error("the notification fake must not call NetGSM")
	}
}

func TestMessageRoundTripsThroughJSON(t *testing.T) {
	in := netgsm.Message{Text: "Merhaba", To: "5321234567", Options: netgsm.Options{Header: "BRAND", Encoding: netgsm.EncodingDefault}}

	raw, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	var out netgsm.Message
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	if out != in {
		t.Errorf("round trip: %+v != %+v", out, in)
	}
	if err := in.Validate(); err != nil {
		t.Error(err)
	}
}

var _ netgsm.Notifiable = (*user)(nil)
