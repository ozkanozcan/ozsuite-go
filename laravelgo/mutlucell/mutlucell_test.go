package mutlucell_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"
	"go.laravel.com/notification"
	"go.laravel.com/notificationtest"

	"github.com/ozkanozcan/ozsuite-go/laravelgo/mutlucell"
)

const xmlDecl = `<?xml version="1.0" encoding="UTF-8"?>`

type request struct {
	Path   string
	Header http.Header
	Body   string
}

type fakeMutlucell struct {
	*httptest.Server
	mu       sync.Mutex
	requests []request
}

func newFake(t *testing.T, response string) *fakeMutlucell {
	t.Helper()

	f := &fakeMutlucell{}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)

		f.mu.Lock()
		f.requests = append(f.requests, request{Path: r.URL.Path, Header: r.Header.Clone(), Body: string(raw)})
		f.mu.Unlock()

		_, _ = io.WriteString(w, response)
	}))
	t.Cleanup(f.Close)

	return f
}

func (f *fakeMutlucell) all() []request {
	f.mu.Lock()
	defer f.mu.Unlock()

	return append([]request(nil), f.requests...)
}

func env(f *fakeMutlucell, extra map[string]string) map[string]string {
	vars := map[string]string{
		"MUTLUCELL_USERNAME":   "user",
		"MUTLUCELL_PASSWORD":   "secret-password",
		"MUTLUCELL_ORIGINATOR": "MYBRAND",
		"MUTLUCELL_API_URL":    f.URL,
	}
	for k, v := range extra {
		vars[k] = v
	}

	return vars
}

func envFor(vars map[string]string) *config.Env { return config.NewEnv(vars) }

func app(t *testing.T, vars map[string]string, configure ...func(*mutlucell.Config)) *laraveltest.Client {
	t.Helper()

	return laraveltest.New(t, laravel.Options{Packages: []laravel.Package{mutlucell.New(configure...)}}, laraveltest.Env(vars))
}

type user struct {
	Name  string
	Phone string
}

func (u *user) MutlucellNumber() string { return u.Phone }

// orderShipped sends one SMS, optionally with its own recipient.
type orderShipped struct {
	Number string
	To     string
}

func (n orderShipped) Messages(context.Context, *user) (notification.Messages, error) {
	return notification.Messages{Channels: []any{mutlucell.Message{
		Text: n.Number + " numaralı siparişiniz yola çıktı.", To: n.To,
	}}}, nil
}

type emptySMS struct{}

func (emptySMS) Messages(context.Context, *user) (notification.Messages, error) {
	return notification.Messages{Channels: []any{mutlucell.Message{}}}, nil
}

func TestRegisterReadsTheEnvironment(t *testing.T) {
	f := newFake(t, "$42#3")
	client := app(t, env(f, map[string]string{
		"MUTLUCELL_CHARSET": "default", "MUTLUCELL_APPEND_UNSUBSCRIBE_LINK": "true", "MUTLUCELL_BRAND_CODE": "B1",
		"MUTLUCELL_TIMEOUT": "5", "MUTLUCELL_CONNECT_TIMEOUT": "2", "MUTLUCELL_LOGGING": "true",
	}))

	mc := mutlucell.From(client.Context())
	cfg := mc.Config()
	if cfg.Username != "user" || cfg.Originator != "MYBRAND" || cfg.Charset != mutlucell.CharsetDefault ||
		!cfg.AppendUnsubscribeLink || cfg.BrandCode != "B1" ||
		cfg.Timeout.Seconds() != 5 || cfg.ConnectTimeout.Seconds() != 2 {
		t.Errorf("config = %v", cfg)
	}

	// MUTLUCELL_API_URL reaches the fake server, so the base URL setting works end to end.
	receipt, err := mc.Send(client.Context(), mutlucell.Message{To: "0532 123 45 67", Text: "hi"})
	if err != nil || receipt.ID != "42" {
		t.Fatalf("receipt %+v, err %v", receipt, err)
	}
	req := f.all()[0]
	want := xmlDecl + `<smspack ka="user" pwd="secret-password" org="MYBRAND" addLinkToEnd="true" brandCode="B1">` +
		`<mesaj><metin>hi</metin><nums>905321234567</nums></mesaj></smspack>`
	if req.Path != "/smsgw-ws/sndblkex" || req.Body != want {
		t.Errorf("request = %+v", req)
	}
}

func TestRegisterDefaults(t *testing.T) {
	f := newFake(t, "$1")
	client := app(t, env(f, nil))

	cfg := mutlucell.From(client.Context()).Config()
	if cfg.Charset != mutlucell.CharsetTurkish || cfg.AppendUnsubscribeLink || cfg.BrandCode != "" ||
		cfg.Timeout.Seconds() != 30 || cfg.ConnectTimeout.Seconds() != 10 {
		t.Errorf("defaults = %v", cfg)
	}
}

func TestRegisterFailsWithoutCredentials(t *testing.T) {
	for name, vars := range map[string]map[string]string{
		"nothing":     {},
		"no password": {"MUTLUCELL_USERNAME": "user"},
		"no username": {"MUTLUCELL_PASSWORD": "secret-password"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := laravel.New(laravel.Options{
				Packages: []laravel.Package{mutlucell.New()},
				Env:      envFor(vars),
			})
			if err == nil {
				t.Fatal("expected the application to refuse to start")
			}
			for _, want := range []string{"MUTLUCELL_USERNAME", "MUTLUCELL_PASSWORD"} {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error %q does not mention %s", err, want)
				}
			}
			if !errors.Is(err, mutlucell.ErrMissingCredentials) || !errors.Is(err, mutlucell.ErrInvalidConfig) {
				t.Errorf("error does not wrap the core sentinels: %v", err)
			}
		})
	}
}

func TestRegisterFailsOnInvalidSettings(t *testing.T) {
	f := newFake(t, "$1")
	for name, tc := range map[string]struct {
		extra map[string]string
		is    error
	}{
		"bad originator": {map[string]string{"MUTLUCELL_ORIGINATOR": "TWELVECHARS1"}, mutlucell.ErrInvalidOriginator},
		"bad charset":    {map[string]string{"MUTLUCELL_CHARSET": "latin1"}, nil},
		"bad proxy":      {map[string]string{"MUTLUCELL_PROXY": "::"}, mutlucell.ErrInvalidConfig},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := laravel.New(laravel.Options{
				Packages: []laravel.Package{mutlucell.New()},
				Env:      envFor(env(f, tc.extra)),
			})
			if err == nil {
				t.Fatal("expected the application to refuse to start")
			}
			if tc.is != nil && !errors.Is(err, tc.is) {
				t.Errorf("error = %v, want %v", err, tc.is)
			}
		})
	}
}

func TestConfigureFunctionsOverrideTheEnvironment(t *testing.T) {
	f := newFake(t, "$1")
	other := newFake(t, "$1")

	client := app(t, env(f, nil), func(c *mutlucell.Config) {
		c.Originator = "OTHER"
		c.BaseURL = other.URL
	}, func(c *mutlucell.Config) { c.BrandCode = "second" })

	if _, err := mutlucell.From(client.Context()).Send(client.Context(), mutlucell.Message{To: "5321234567", Text: "hi"}); err != nil {
		t.Fatal(err)
	}
	if len(f.all()) != 0 || len(other.all()) != 1 {
		t.Fatalf("base URL override ignored: env server %d, override server %d", len(f.all()), len(other.all()))
	}
	if body := other.all()[0].Body; !strings.Contains(body, `org="OTHER"`) || !strings.Contains(body, `brandCode="second"`) {
		t.Errorf("body = %v", body)
	}
}

func TestConfigureCanSupplyCredentials(t *testing.T) {
	f := newFake(t, "$1")
	client := app(t, map[string]string{"MUTLUCELL_API_URL": f.URL}, func(c *mutlucell.Config) {
		c.Username, c.Password = "user", "secret-password"
	})

	if _, err := mutlucell.From(client.Context()).Send(client.Context(), mutlucell.Message{To: "5321234567", Text: "hi"}); err != nil {
		t.Fatal(err)
	}
}

func TestRegisterIsRepeatable(t *testing.T) {
	f := newFake(t, "$1")
	pkg := mutlucell.New()

	for range 2 {
		client := laraveltest.New(t, laravel.Options{Packages: []laravel.Package{pkg}}, laraveltest.Env(env(f, nil)))
		if mutlucell.From(client.Context()) == nil || pkg.Client() == nil {
			t.Fatal("no client after Register")
		}
	}
}

func TestClientBeforeRegisterIsNil(t *testing.T) {
	if mutlucell.New().Client() != nil {
		t.Error("Client must be nil before Register")
	}
}

func TestClientHelperMethodsWorkThroughFrom(t *testing.T) {
	f := newFake(t, "$12.5")
	client := app(t, env(f, nil))

	balance, err := mutlucell.From(client.Context()).Balance(client.Context())
	if err != nil || balance.Credits != 12.5 {
		t.Fatalf("balance %+v, err %v", balance, err)
	}
}

func TestChannelSendsToTheNotifiable(t *testing.T) {
	f := newFake(t, "$1#2")
	client := app(t, env(f, nil))

	err := notification.Send(client.Context(), orderShipped{Number: "A-1042"}, &user{Name: "Ayşe", Phone: "0532 123 45 67"})
	if err != nil {
		t.Fatal(err)
	}

	reqs := f.all()
	if len(reqs) != 1 {
		t.Fatalf("%d requests, want 1", len(reqs))
	}
	want := xmlDecl + `<smspack ka="user" pwd="secret-password" org="MYBRAND" charset="turkish">` +
		`<mesaj><metin>A-1042 numaralı siparişiniz yola çıktı.</metin><nums>905321234567</nums></mesaj></smspack>`
	if reqs[0].Path != "/smsgw-ws/sndblkex" || reqs[0].Body != want {
		t.Errorf("request = %+v", reqs[0])
	}
	if got := reqs[0].Header.Get("Content-Type"); got != "text/xml; charset=UTF-8" {
		t.Errorf("Content-Type = %q", got)
	}
}

func TestChannelMessageNumberWinsOverTheRoute(t *testing.T) {
	f := newFake(t, "$1")
	client := app(t, env(f, nil))

	if err := notification.Send(client.Context(), orderShipped{Number: "B-7", To: "+90 544 123 45 67"}, &user{Phone: "05321234567"}); err != nil {
		t.Fatal(err)
	}
	body := f.all()[0].Body
	if !strings.Contains(body, "<nums>905441234567</nums>") || strings.Contains(body, "905321234567") {
		t.Errorf("body = %s, want the message's own number", body)
	}
}

func TestChannelSkipsANotifiableWithoutANumber(t *testing.T) {
	f := newFake(t, "$1")
	client := app(t, env(f, nil))

	if err := notification.Send(client.Context(), orderShipped{Number: "C-1"}, &user{Name: "no phone"}); err != nil {
		t.Fatal(err)
	}
	if n := len(f.all()); n != 0 {
		t.Errorf("%d requests for a notifiable without a number", n)
	}
}

func TestChannelRefusesAnInvalidMessageBeforeSending(t *testing.T) {
	f := newFake(t, "$1")
	client := app(t, env(f, nil))

	err := notification.Send(client.Context(), emptySMS{}, &user{Phone: "5321234567"})
	if !errors.Is(err, mutlucell.ErrEmptyMessage) {
		t.Errorf("error = %v, want ErrEmptyMessage", err)
	}
	if len(f.all()) != 0 {
		t.Error("an invalid message reached Mutlucell")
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
		{"auth", "23", "5321234567", mutlucell.ErrAuth, true},
		{"not activated", "30", "5321234567", mutlucell.ErrAuth, true},
		{"originator", "21", "5321234567", mutlucell.ErrOriginatorNotOwned, true},
		{"credit", "22", "5321234567", mutlucell.ErrInsufficientCredit, true},
		{"malformed", "20", "5321234567", mutlucell.ErrInvalidRequest, true},
		{"busy", "24", "5321234567", mutlucell.ErrUnavailable, false},
		{"smsc stopped", "25", "5321234567", mutlucell.ErrUnavailable, false},
		{"bad number", "$1", "212 123 45 67", mutlucell.ErrInvalidPhone, true},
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
	f := newFake(t, "$1")
	client := app(t, env(f, nil))
	sent := notificationtest.New(client)
	u := &user{Phone: "5321234567"}

	if err := notification.Send(client.Context(), orderShipped{Number: "E-5"}, u); err != nil {
		t.Fatal(err)
	}
	sent.AssertSentTo(u, func(s notificationtest.Sent[orderShipped]) bool {
		msg, ok := s.Message[mutlucell.Message]()

		return ok && strings.HasPrefix(msg.Text, "E-5")
	})
	if len(f.all()) != 0 {
		t.Error("the notification fake must not call Mutlucell")
	}
}

func TestMessageRoundTripsThroughJSON(t *testing.T) {
	yes := true
	in := mutlucell.Message{Text: "Merhaba", To: "5321234567", Options: mutlucell.Options{
		Originator: "BRAND", Charset: mutlucell.CharsetDefault, AppendUnsubscribeLink: &yes,
	}}

	raw, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	var out mutlucell.Message
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(out, in) {
		t.Errorf("round trip: %+v != %+v", out, in)
	}
	if err := in.Validate(); err != nil {
		t.Error(err)
	}
}

var _ mutlucell.Notifiable = (*user)(nil)
