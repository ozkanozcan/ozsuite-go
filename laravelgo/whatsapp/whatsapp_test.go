package whatsapp_test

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

	"github.com/ozkanozcan/ozsuite-go/laravelgo/whatsapp"
)

const (
	token  = "EAAtesttoken123"
	okBody = `{"messaging_product":"whatsapp","messages":[{"id":"wamid.abc123"}]}`
)

type request struct {
	Path string
	Auth string
	Body map[string]any
}

type fakeMeta struct {
	*httptest.Server
	mu       sync.Mutex
	requests []request
}

func newFake(t *testing.T, status int, response string) *fakeMeta {
	t.Helper()

	f := &fakeMeta{}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var body map[string]any
		_ = json.Unmarshal(raw, &body)

		f.mu.Lock()
		f.requests = append(f.requests, request{Path: r.URL.Path, Auth: r.Header.Get("Authorization"), Body: body})
		f.mu.Unlock()

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, response)
	}))
	t.Cleanup(f.Close)

	return f
}

func (f *fakeMeta) all() []request {
	f.mu.Lock()
	defer f.mu.Unlock()

	return append([]request(nil), f.requests...)
}

func env(f *fakeMeta, extra map[string]string) map[string]string {
	vars := map[string]string{
		"WHATSAPP_PHONE_NUMBER_ID": "1234567890",
		"WHATSAPP_ACCESS_TOKEN":    token,
		"WHATSAPP_API_URL":         f.URL + "/v27.0",
		"WHATSAPP_RETRY_SLEEP_MS":  "1",
	}
	for k, v := range extra {
		vars[k] = v
	}

	return vars
}

func app(t *testing.T, vars map[string]string, configure ...func(*whatsapp.Config)) *laraveltest.Client {
	t.Helper()

	return laraveltest.New(t, laravel.Options{Packages: []laravel.Package{whatsapp.New(configure...)}}, laraveltest.Env(vars))
}

type user struct {
	Name  string
	Phone string
}

func (u *user) WhatsAppNumber() string { return u.Phone }

var _ whatsapp.Notifiable = (*user)(nil)

// orderShipped sends one text message, optionally with its own recipient.
type orderShipped struct {
	Number string
	To     string
}

func (n orderShipped) Messages(context.Context, *user) (notification.Messages, error) {
	return notification.Messages{Channels: []any{whatsapp.Message{
		Text: "*Order shipped!* #" + n.Number, To: n.To,
	}}}, nil
}

type templated struct{}

func (templated) Messages(context.Context, *user) (notification.Messages, error) {
	return notification.Messages{Channels: []any{
		whatsapp.NewTemplateMessage("order_shipped", "tr", whatsapp.BodyComponent("#1234")),
	}}, nil
}

type emptyMessage struct{}

func (emptyMessage) Messages(context.Context, *user) (notification.Messages, error) {
	return notification.Messages{Channels: []any{whatsapp.Message{}}}, nil
}

func TestRegisterReadsTheEnvironment(t *testing.T) {
	f := newFake(t, 200, okBody)
	client := app(t, env(f, map[string]string{
		"WHATSAPP_TO": " +905550000000 ", "WHATSAPP_TIMEOUT": "5", "WHATSAPP_CONNECT_TIMEOUT": "2",
		"WHATSAPP_RETRY_TIMES": "5", "WHATSAPP_LOGGING": "true",
	}))

	wc := whatsapp.From(client.Context())
	cfg := wc.Config()
	if cfg.PhoneNumberID != "1234567890" || cfg.AccessToken != token || cfg.To != "+905550000000" ||
		cfg.Timeout.Seconds() != 5 || cfg.ConnectTimeout.Seconds() != 2 || cfg.RetryTimes != 5 ||
		cfg.RetrySleep.Milliseconds() != 1 {
		t.Errorf("config = %v", cfg)
	}

	// WHATSAPP_API_URL reaches the fake server, so the base URL setting works end to end.
	receipt, err := wc.SendText(client.Context(), "+905551234567", "hi")
	if err != nil || receipt.MessageID != "wamid.abc123" {
		t.Fatalf("receipt %+v, err %v", receipt, err)
	}
	req := f.all()[0]
	if req.Path != "/v27.0/1234567890/messages" || req.Auth != "Bearer "+token {
		t.Errorf("request = %+v", req)
	}
}

func TestRegisterReadsTheProxy(t *testing.T) {
	f := newFake(t, 200, okBody)
	cfg := whatsapp.From(app(t, env(f, map[string]string{"WHATSAPP_PROXY": "http://proxy.local:8080"})).Context()).Config()
	if cfg.Proxy != "http://proxy.local:8080" {
		t.Errorf("Proxy = %q", cfg.Proxy)
	}
}

func TestRegisterDefaults(t *testing.T) {
	f := newFake(t, 200, okBody)
	vars := env(f, nil)
	delete(vars, "WHATSAPP_RETRY_SLEEP_MS")
	cfg := whatsapp.From(app(t, vars).Context()).Config()

	if cfg.Timeout.Seconds() != 30 || cfg.ConnectTimeout.Seconds() != 10 || cfg.RetryTimes != 3 || cfg.RetrySleep.Milliseconds() != 1000 {
		t.Errorf("defaults = %v", cfg)
	}
}

func TestRetryTimesZeroDisablesRetries(t *testing.T) {
	f := newFake(t, 429, "")
	client := app(t, env(f, map[string]string{"WHATSAPP_RETRY_TIMES": "0"}))

	_, err := whatsapp.From(client.Context()).SendText(client.Context(), "+90555", "hi")
	if !errors.Is(err, whatsapp.ErrRateLimited) || len(f.all()) != 1 {
		t.Errorf("err = %v, requests = %d", err, len(f.all()))
	}
}

func TestRegisterFailsWithoutCredentials(t *testing.T) {
	tests := []struct {
		name string
		vars map[string]string
		want string
		is   error
	}{
		{"nothing", map[string]string{}, "WHATSAPP_ACCESS_TOKEN", whatsapp.ErrMissingToken},
		{"no phone id", map[string]string{"WHATSAPP_ACCESS_TOKEN": token}, "WHATSAPP_PHONE_NUMBER_ID", whatsapp.ErrMissingPhoneNumberID},
		{"no token", map[string]string{"WHATSAPP_PHONE_NUMBER_ID": "1"}, "WHATSAPP_ACCESS_TOKEN", whatsapp.ErrMissingToken},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := laravel.New(laravel.Options{
				Packages: []laravel.Package{whatsapp.New()},
				Env:      config.NewEnv(tc.vars),
			})
			if err == nil {
				t.Fatal("expected the application to refuse to start")
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("error %q does not mention %s", err, tc.want)
			}
			if !errors.Is(err, tc.is) || !errors.Is(err, whatsapp.ErrInvalidConfig) {
				t.Errorf("error does not wrap the core sentinels: %v", err)
			}
		})
	}
}

func TestConfigureFunctionsOverrideTheEnvironment(t *testing.T) {
	f := newFake(t, 200, okBody)
	other := newFake(t, 200, okBody)

	client := app(t, env(f, nil), func(c *whatsapp.Config) {
		c.PhoneNumberID = "999"
		c.BaseURL = other.URL + "/v21.0"
	}, func(c *whatsapp.Config) { c.To = "+90111" })

	wc := whatsapp.From(client.Context())
	if _, err := wc.Deliver(client.Context(), "", whatsapp.NewTextMessage("hi")); err != nil {
		t.Fatal(err)
	}
	if len(f.all()) != 0 || len(other.all()) != 1 {
		t.Fatalf("base URL override ignored: env server %d, override server %d", len(f.all()), len(other.all()))
	}
	if req := other.all()[0]; req.Path != "/v21.0/999/messages" || req.Body["to"] != "+90111" {
		t.Errorf("request = %+v", req)
	}
}

func TestConfigureCanSupplyCredentials(t *testing.T) {
	f := newFake(t, 200, okBody)
	client := app(t, map[string]string{"WHATSAPP_API_URL": f.URL}, func(c *whatsapp.Config) {
		c.PhoneNumberID, c.AccessToken = "1", token
	})

	if _, err := whatsapp.From(client.Context()).SendText(client.Context(), "+90555", "hi"); err != nil {
		t.Fatal(err)
	}
}

func TestRegisterIsRepeatable(t *testing.T) {
	f := newFake(t, 200, okBody)
	pkg := whatsapp.New()

	for range 2 {
		client := laraveltest.New(t, laravel.Options{Packages: []laravel.Package{pkg}}, laraveltest.Env(env(f, nil)))
		if whatsapp.From(client.Context()) == nil || pkg.Client() == nil {
			t.Fatal("no client after Register")
		}
	}
}

func TestChannelSendsTextToTheNotifiable(t *testing.T) {
	f := newFake(t, 200, okBody)
	client := app(t, env(f, nil))

	if err := notification.Send(client.Context(), orderShipped{Number: "A-1042"}, &user{Name: "Ayşe", Phone: "+905551234567"}); err != nil {
		t.Fatal(err)
	}

	reqs := f.all()
	if len(reqs) != 1 {
		t.Fatalf("%d requests, want 1", len(reqs))
	}
	if reqs[0].Auth != "Bearer "+token || reqs[0].Path != "/v27.0/1234567890/messages" {
		t.Errorf("request = %+v", reqs[0])
	}
	body := reqs[0].Body
	text, _ := body["text"].(map[string]any)
	if body["to"] != "+905551234567" || body["type"] != "text" || body["messaging_product"] != "whatsapp" ||
		text["body"] != "*Order shipped!* #A-1042" || text["preview_url"] != true {
		t.Errorf("body = %v", body)
	}
}

func TestChannelSendsTemplates(t *testing.T) {
	f := newFake(t, 200, okBody)
	client := app(t, env(f, nil))

	if err := notification.Send(client.Context(), templated{}, &user{Phone: "+905551234567"}); err != nil {
		t.Fatal(err)
	}
	body := f.all()[0].Body
	tpl, _ := body["template"].(map[string]any)
	if body["type"] != "template" || tpl["name"] != "order_shipped" || tpl["language"].(map[string]any)["code"] != "tr" {
		t.Errorf("body = %v", body)
	}
	comps, _ := json.Marshal(tpl["components"])
	if string(comps) != `[{"parameters":[{"text":"#1234","type":"text"}],"type":"body"}]` {
		t.Errorf("components = %s", comps)
	}
}

func TestChannelMessageNumberWinsOverTheRoute(t *testing.T) {
	f := newFake(t, 200, okBody)
	client := app(t, env(f, map[string]string{"WHATSAPP_TO": "+90333"}))

	if err := notification.Send(client.Context(), orderShipped{Number: "B-7", To: "+905441234567"}, &user{Phone: "+905321234567"}); err != nil {
		t.Fatal(err)
	}
	if to := f.all()[0].Body["to"]; to != "+905441234567" {
		t.Errorf("to = %v, want the message's own number", to)
	}
}

func TestChannelSkipsANotifiableWithoutANumber(t *testing.T) {
	f := newFake(t, 200, okBody)
	client := app(t, env(f, map[string]string{"WHATSAPP_TO": "+90333"}))

	if err := notification.Send(client.Context(), orderShipped{Number: "C-1"}, &user{Name: "no phone"}); err != nil {
		t.Fatal(err)
	}
	if n := len(f.all()); n != 0 {
		t.Errorf("%d requests for a notifiable without a number", n)
	}
}

func TestChannelRefusesAnInvalidMessageBeforeSending(t *testing.T) {
	f := newFake(t, 200, okBody)
	client := app(t, env(f, nil))

	err := notification.Send(client.Context(), emptyMessage{}, &user{Phone: "+905551234567"})
	if !errors.Is(err, whatsapp.ErrEmptyMessage) {
		t.Errorf("error = %v, want ErrEmptyMessage", err)
	}
	if len(f.all()) != 0 {
		t.Error("an invalid message reached Meta")
	}
}

func TestChannelErrorsKeepTheirTypeAndPermanence(t *testing.T) {
	meta := func(code int, msg string) string {
		b, _ := json.Marshal(map[string]any{"error": map[string]any{"message": msg, "type": "OAuthException", "code": code, "fbtrace_id": "T1"}})
		return string(b)
	}
	tests := []struct {
		name      string
		status    int
		response  string
		is        error
		code      int
		permanent bool
	}{
		{"expired token", 401, meta(190, "expired"), whatsapp.ErrAuth, 190, true},
		{"invalid number", 400, meta(131009, "bad"), whatsapp.ErrInvalidNumber, 131009, true},
		{"not on whatsapp", 400, meta(131026, "undeliverable"), whatsapp.ErrNotOnWhatsApp, 131026, true},
		{"not allowed", 400, meta(131030, "not allowed"), whatsapp.ErrRecipientNotAllowed, 131030, true},
		{"outside window", 400, meta(131047, "window"), whatsapp.ErrOutsideWindow, 131047, true},
		{"app rate limit", 400, meta(4, "limit"), whatsapp.ErrRateLimited, 4, false},
		{"account rate limit", 400, meta(80007, "limit"), whatsapp.ErrRateLimited, 80007, false},
		{"service unavailable", 503, meta(2, "down"), &whatsapp.APIError{Code: 2}, 2, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := newFake(t, tc.status, tc.response)
			client := app(t, env(f, nil))

			err := notification.Send(client.Context(), orderShipped{Number: "D-1"}, &user{Phone: "+905551234567"})
			if !errors.Is(err, tc.is) {
				t.Fatalf("error = %v, want %v", err, tc.is)
			}
			var apiErr *whatsapp.APIError
			if !errors.As(err, &apiErr) || apiErr.Code != tc.code || apiErr.FBTraceID != "T1" {
				t.Errorf("apiErr = %+v", apiErr)
			}
			var p interface{ Permanent() bool }
			if !errors.As(err, &p) || p.Permanent() != tc.permanent {
				t.Errorf("Permanent mismatch for %v (want %v)", err, tc.permanent)
			}
		})
	}
}

func TestChannelRetriesRateLimitedSends(t *testing.T) {
	f := newFake(t, 429, "")
	client := app(t, env(f, map[string]string{"WHATSAPP_RETRY_TIMES": "2"}))

	err := notification.Send(client.Context(), orderShipped{Number: "R-1"}, &user{Phone: "+905551234567"})
	if !errors.Is(err, whatsapp.ErrRateLimited) {
		t.Fatalf("error = %v", err)
	}
	if n := len(f.all()); n != 3 {
		t.Errorf("%d requests, want 3", n)
	}
}

func TestFakeRecordsTheMessage(t *testing.T) {
	f := newFake(t, 200, okBody)
	client := app(t, env(f, nil))
	sent := notificationtest.New(client)
	u := &user{Phone: "+905551234567"}

	if err := notification.Send(client.Context(), orderShipped{Number: "E-5"}, u); err != nil {
		t.Fatal(err)
	}
	sent.AssertSentTo(u, func(s notificationtest.Sent[orderShipped]) bool {
		msg, ok := s.Message[whatsapp.Message]()

		return ok && strings.Contains(msg.Text, "E-5")
	})
	if len(f.all()) != 0 {
		t.Error("the notification fake must not call Meta")
	}
}

func TestMessageRoundTripsThroughJSON(t *testing.T) {
	for _, in := range []whatsapp.Message{
		{Text: "Merhaba", To: "+905551234567", NoPreview: true},
		whatsapp.NewTemplateMessage("order_shipped", "tr", whatsapp.BodyComponent("#1234")),
	} {
		raw, err := json.Marshal(in)
		if err != nil {
			t.Fatal(err)
		}
		var out whatsapp.Message
		if err := json.Unmarshal(raw, &out); err != nil {
			t.Fatal(err)
		}
		again, _ := json.Marshal(out)
		if string(again) != string(raw) || out.IsTemplate() != in.IsTemplate() {
			t.Errorf("round trip: %s != %s", again, raw)
		}
		if err := out.Validate(); err != nil {
			t.Error(err)
		}
	}
}

func TestChannelNameIsStable(t *testing.T) {
	if whatsapp.ChannelName != "whatsapp" {
		t.Errorf("ChannelName = %q", whatsapp.ChannelName)
	}
}
