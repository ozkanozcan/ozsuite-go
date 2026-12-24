package iletimerkezi_test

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
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"
	"go.laravel.com/notification"
	"go.laravel.com/notificationtest"

	"github.com/ozkanozcan/ozsuite-go/laravelgo/iletimerkezi"
)

type request struct {
	Path   string
	Header http.Header
	Body   map[string]any
}

type fakeProvider struct {
	*httptest.Server
	mu       sync.Mutex
	requests []request
}

func newFake(t *testing.T, response string) *fakeProvider {
	t.Helper()

	f := &fakeProvider{}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var body map[string]any
		_ = json.Unmarshal(raw, &body)

		f.mu.Lock()
		f.requests = append(f.requests, request{Path: r.URL.Path, Header: r.Header.Clone(), Body: body})
		f.mu.Unlock()

		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, response)
	}))
	t.Cleanup(f.Close)

	return f
}

func (f *fakeProvider) all() []request {
	f.mu.Lock()
	defer f.mu.Unlock()

	return append([]request(nil), f.requests...)
}

func (r request) order() map[string]any {
	req, _ := r.Body["request"].(map[string]any)
	order, _ := req["order"].(map[string]any)

	return order
}

func (r request) auth() map[string]any {
	req, _ := r.Body["request"].(map[string]any)
	auth, _ := req["authentication"].(map[string]any)

	return auth
}

func (r request) numbers() []any {
	msg, _ := r.order()["message"].(map[string]any)
	rec, _ := msg["receipents"].(map[string]any)
	numbers, _ := rec["number"].([]any)

	return numbers
}

const okResponse = `{"response":{"status":{"code":"200","message":"ok"},"order":{"id":"42"}}}`

func statusResponse(code string) string {
	return `{"response":{"status":{"code":"` + code + `","message":"x"}}}`
}

func env(f *fakeProvider, extra map[string]string) map[string]string {
	vars := map[string]string{
		"ILETIMERKEZI_KEY":     "the-key",
		"ILETIMERKEZI_HASH":    "the-hash",
		"ILETIMERKEZI_SENDER":  "MYBRAND",
		"ILETIMERKEZI_API_URL": f.URL,
	}
	for k, v := range extra {
		vars[k] = v
	}

	return vars
}

func envFor(vars map[string]string) *config.Env { return config.NewEnv(vars) }

func app(t *testing.T, vars map[string]string, configure ...func(*iletimerkezi.Config)) *laraveltest.Client {
	t.Helper()

	return laraveltest.New(t, laravel.Options{Packages: []laravel.Package{iletimerkezi.New(configure...)}}, laraveltest.Env(vars))
}

type user struct {
	Name  string
	Phone string
}

func (u *user) IletiMerkeziNumber() string { return u.Phone }

// orderShipped sends one SMS, optionally with its own recipient.
type orderShipped struct {
	Number string
	To     string
}

func (n orderShipped) Messages(context.Context, *user) (notification.Messages, error) {
	return notification.Messages{Channels: []any{iletimerkezi.Message{
		Text: n.Number + " numaralı siparişiniz yola çıktı.", To: n.To,
	}}}, nil
}

type emptySMS struct{}

func (emptySMS) Messages(context.Context, *user) (notification.Messages, error) {
	return notification.Messages{Channels: []any{iletimerkezi.Message{}}}, nil
}

func TestRegisterReadsTheEnvironment(t *testing.T) {
	f := newFake(t, okResponse)
	client := app(t, env(f, map[string]string{
		"ILETIMERKEZI_IYS": "false", "ILETIMERKEZI_IYS_LIST": "TACIR",
		"ILETIMERKEZI_TIMEOUT": "5", "ILETIMERKEZI_CONNECT_TIMEOUT": "2", "ILETIMERKEZI_LOGGING": "true",
	}))

	ic := iletimerkezi.From(client.Context())
	cfg := ic.Config()
	if cfg.Key != "the-key" || cfg.Sender != "MYBRAND" || !cfg.DisableIYS || cfg.IYSList != iletimerkezi.IYSTradesperson ||
		cfg.Timeout.Seconds() != 5 || cfg.ConnectTimeout.Seconds() != 2 {
		t.Errorf("config = %v", cfg)
	}

	// ILETIMERKEZI_API_URL reaches the fake server, so the base URL setting works end to end.
	receipt, err := ic.Send(client.Context(), iletimerkezi.Message{To: "0532 123 45 67", Text: "hi"})
	if err != nil || receipt.OrderID != "42" {
		t.Fatalf("receipt %+v, err %v", receipt, err)
	}
	req := f.all()[0]
	if req.Path != "/v1/send-sms/json" || req.auth()["key"] != "the-key" || req.auth()["hash"] != "the-hash" ||
		req.order()["iys"] != "0" || req.order()["iysList"] != "TACIR" || req.order()["sender"] != "MYBRAND" {
		t.Errorf("request = %+v", req)
	}
}

func TestRegisterDefaults(t *testing.T) {
	f := newFake(t, okResponse)
	client := app(t, env(f, nil))

	cfg := iletimerkezi.From(client.Context()).Config()
	if cfg.DisableIYS || cfg.IYSList != iletimerkezi.IYSIndividual || cfg.Timeout.Seconds() != 30 || cfg.ConnectTimeout.Seconds() != 10 {
		t.Errorf("defaults = %v", cfg)
	}
}

func TestRegisterFailsWithoutCredentials(t *testing.T) {
	for name, vars := range map[string]map[string]string{
		"nothing": {},
		"no hash": {"ILETIMERKEZI_KEY": "the-key"},
		"no key":  {"ILETIMERKEZI_HASH": "the-hash"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := laravel.New(laravel.Options{
				Packages: []laravel.Package{iletimerkezi.New()},
				Env:      envFor(vars),
			})
			if err == nil {
				t.Fatal("expected the application to refuse to start")
			}
			for _, want := range []string{"ILETIMERKEZI_KEY", "ILETIMERKEZI_HASH"} {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error %q does not mention %s", err, want)
				}
			}
			if !errors.Is(err, iletimerkezi.ErrMissingCredentials) || !errors.Is(err, iletimerkezi.ErrInvalidConfig) {
				t.Errorf("error does not wrap the core sentinels: %v", err)
			}
		})
	}
}

func TestRegisterFailsOnAnInvalidIYSList(t *testing.T) {
	f := newFake(t, okResponse)
	_, err := laravel.New(laravel.Options{
		Packages: []laravel.Package{iletimerkezi.New()},
		Env:      envFor(env(f, map[string]string{"ILETIMERKEZI_IYS_LIST": "nope"})),
	})
	if err == nil {
		t.Fatal("expected the application to refuse to start")
	}
}

func TestConfigureFunctionsOverrideTheEnvironment(t *testing.T) {
	f := newFake(t, okResponse)
	other := newFake(t, okResponse)

	client := app(t, env(f, nil), func(c *iletimerkezi.Config) {
		c.Sender = "OTHER"
		c.BaseURL = other.URL
	}, func(c *iletimerkezi.Config) { c.IYSList = iletimerkezi.IYSTradesperson })

	if _, err := iletimerkezi.From(client.Context()).Send(client.Context(), iletimerkezi.Message{To: "5321234567", Text: "hi"}); err != nil {
		t.Fatal(err)
	}
	if len(f.all()) != 0 || len(other.all()) != 1 {
		t.Fatalf("base URL override ignored: env server %d, override server %d", len(f.all()), len(other.all()))
	}
	if order := other.all()[0].order(); order["sender"] != "OTHER" || order["iysList"] != "TACIR" {
		t.Errorf("order = %v", order)
	}
}

func TestConfigureCanSupplyCredentials(t *testing.T) {
	f := newFake(t, okResponse)
	client := app(t, map[string]string{"ILETIMERKEZI_API_URL": f.URL}, func(c *iletimerkezi.Config) {
		c.Key, c.Hash, c.Sender = "the-key", "the-hash", "MYBRAND"
	})

	if _, err := iletimerkezi.From(client.Context()).Send(client.Context(), iletimerkezi.Message{To: "5321234567", Text: "hi"}); err != nil {
		t.Fatal(err)
	}
}

func TestRegisterIsRepeatable(t *testing.T) {
	f := newFake(t, okResponse)
	pkg := iletimerkezi.New()

	for range 2 {
		client := laraveltest.New(t, laravel.Options{Packages: []laravel.Package{pkg}}, laraveltest.Env(env(f, nil)))
		if iletimerkezi.From(client.Context()) == nil || pkg.Client() == nil {
			t.Fatal("no client after Register")
		}
	}
}

func TestChannelSendsToTheNotifiable(t *testing.T) {
	f := newFake(t, okResponse)
	client := app(t, env(f, nil))

	err := notification.Send(client.Context(), orderShipped{Number: "A-1042"}, &user{Name: "Ayşe", Phone: "0532 123 45 67"})
	if err != nil {
		t.Fatal(err)
	}

	reqs := f.all()
	if len(reqs) != 1 {
		t.Fatalf("%d requests, want 1", len(reqs))
	}
	if reqs[0].Path != "/v1/send-sms/json" || reqs[0].auth()["key"] != "the-key" {
		t.Errorf("request = %+v", reqs[0])
	}
	msg := reqs[0].order()["message"].(map[string]any)
	if msg["text"] != "A-1042 numaralı siparişiniz yola çıktı." || !reflect.DeepEqual(reqs[0].numbers(), []any{"905321234567"}) {
		t.Errorf("message = %v", msg)
	}
	if reqs[0].order()["sender"] != "MYBRAND" || reqs[0].order()["iys"] != "1" || reqs[0].order()["iysList"] != "BIREYSEL" {
		t.Errorf("order = %v", reqs[0].order())
	}
}

func TestChannelMessageNumberWinsOverTheRoute(t *testing.T) {
	f := newFake(t, okResponse)
	client := app(t, env(f, nil))

	if err := notification.Send(client.Context(), orderShipped{Number: "B-7", To: "+90 544 123 45 67"}, &user{Phone: "05321234567"}); err != nil {
		t.Fatal(err)
	}
	if got := f.all()[0].numbers(); !reflect.DeepEqual(got, []any{"905441234567"}) {
		t.Errorf("numbers = %v, want the message's own number", got)
	}
}

func TestChannelSkipsANotifiableWithoutANumber(t *testing.T) {
	f := newFake(t, okResponse)
	client := app(t, env(f, nil))

	if err := notification.Send(client.Context(), orderShipped{Number: "C-1"}, &user{Name: "no phone"}); err != nil {
		t.Fatal(err)
	}
	if n := len(f.all()); n != 0 {
		t.Errorf("%d requests for a notifiable without a number", n)
	}
}

func TestChannelRefusesAnInvalidMessageBeforeSending(t *testing.T) {
	f := newFake(t, okResponse)
	client := app(t, env(f, nil))

	err := notification.Send(client.Context(), emptySMS{}, &user{Phone: "5321234567"})
	if !errors.Is(err, iletimerkezi.ErrEmptyMessage) {
		t.Errorf("error = %v, want ErrEmptyMessage", err)
	}
	if len(f.all()) != 0 {
		t.Error("an invalid message reached İleti Merkezi")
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
		{"auth", statusResponse("401"), "5321234567", iletimerkezi.ErrAuth, true},
		{"sender", statusResponse("450"), "5321234567", iletimerkezi.ErrInvalidSender, true},
		{"duplicate", statusResponse("451"), "5321234567", iletimerkezi.ErrDuplicate, true},
		{"balance", statusResponse("402"), "5321234567", iletimerkezi.ErrInsufficientBalance, false},
		{"unavailable", statusResponse("503"), "5321234567", iletimerkezi.ErrUnavailable, false},
		{"bad number", okResponse, "212 123 45 67", iletimerkezi.ErrInvalidPhone, true},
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
	f := newFake(t, okResponse)
	client := app(t, env(f, nil))
	sent := notificationtest.New(client)
	u := &user{Phone: "5321234567"}

	if err := notification.Send(client.Context(), orderShipped{Number: "E-5"}, u); err != nil {
		t.Fatal(err)
	}
	sent.AssertSentTo(u, func(s notificationtest.Sent[orderShipped]) bool {
		msg, ok := s.Message[iletimerkezi.Message]()

		return ok && strings.HasPrefix(msg.Text, "E-5")
	})
	if len(f.all()) != 0 {
		t.Error("the notification fake must not call İleti Merkezi")
	}
}

func TestMessageRoundTripsThroughJSON(t *testing.T) {
	in := iletimerkezi.Message{Text: "Merhaba", To: "5321234567", Options: iletimerkezi.Options{
		Sender:  "BRAND",
		SendAt:  time.Date(2026, 12, 24, 9, 30, 0, 0, time.UTC),
		IYS:     iletimerkezi.Bool(false),
		IYSList: iletimerkezi.IYSTradesperson,
	}}

	raw, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	var out iletimerkezi.Message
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

var _ iletimerkezi.Notifiable = (*user)(nil)
