package telegram_test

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

	"github.com/ozkanozcan/ozsuite-go/laravelgo/telegram"
)

const token = "123456:AAEhBP0av28"

type request struct {
	Path string
	Body map[string]any
}

type fakeTelegram struct {
	*httptest.Server
	mu       sync.Mutex
	requests []request
	reply    func(n int) (int, string)
}

func newFake(t *testing.T, reply func(n int) (int, string)) *fakeTelegram {
	t.Helper()
	if reply == nil {
		reply = func(int) (int, string) { return 200, `{"ok":true,"result":{"message_id":7,"chat":{"id":1}}}` }
	}

	f := &fakeTelegram{reply: reply}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var body map[string]any
		_ = json.Unmarshal(raw, &body)

		f.mu.Lock()
		f.requests = append(f.requests, request{Path: r.URL.Path, Body: body})
		status, resp := f.reply(len(f.requests) - 1)
		f.mu.Unlock()

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, resp)
	}))
	t.Cleanup(f.Close)

	return f
}

func (f *fakeTelegram) all() []request {
	f.mu.Lock()
	defer f.mu.Unlock()

	return append([]request(nil), f.requests...)
}

func env(f *fakeTelegram, extra map[string]string) map[string]string {
	vars := map[string]string{
		"TELEGRAM_BOT_TOKEN": token,
		"TELEGRAM_API_URL":   f.URL,
	}
	for k, v := range extra {
		vars[k] = v
	}

	return vars
}

func app(t *testing.T, vars map[string]string, configure ...func(*telegram.Config)) *laraveltest.Client {
	t.Helper()

	return laraveltest.New(t, laravel.Options{Packages: []laravel.Package{telegram.New(configure...)}}, laraveltest.Env(vars))
}

type user struct {
	Name string
	Chat string
}

func (u *user) TelegramChatID() string { return u.Chat }

// invoicePaid sends one Telegram message, optionally with its own recipient.
type invoicePaid struct {
	ID int
	To string
}

func (n invoicePaid) Messages(context.Context, *user) (notification.Messages, error) {
	return notification.Messages{Channels: []any{
		telegram.NewMessage("<b>Invoice paid</b>").WithTo(n.To).WithButton("View", "https://example.com/invoices"),
	}}, nil
}

type emptyMessage struct{}

func (emptyMessage) Messages(context.Context, *user) (notification.Messages, error) {
	return notification.Messages{Channels: []any{telegram.Message{}}}, nil
}

func TestRegisterReadsTheEnvironment(t *testing.T) {
	f := newFake(t, nil)
	client := app(t, env(f, map[string]string{
		"TELEGRAM_CHAT_ID": "@default_channel", "TELEGRAM_PARSE_MODE": "markdownv2",
		"TELEGRAM_DISABLE_PREVIEW": "true", "TELEGRAM_DISABLE_NOTIFICATION": "true",
		"TELEGRAM_TIMEOUT": "5", "TELEGRAM_CONNECT_TIMEOUT": "2",
		"TELEGRAM_RETRY_TIMES": "1", "TELEGRAM_RETRY_SLEEP_MS": "5", "TELEGRAM_LOGGING": "true",
	}))

	tc := telegram.From(client.Context())
	cfg := tc.Config()
	if cfg.Token != token || cfg.ChatID != "@default_channel" || cfg.ParseMode != telegram.ParseModeMarkdownV2 ||
		!cfg.DisablePreview || !cfg.DisableNotification || cfg.Timeout != 5*time.Second || cfg.ConnectTimeout != 2*time.Second ||
		cfg.RetryTimes != 1 || cfg.RetrySleep != 5*time.Millisecond {
		t.Errorf("config = %v", cfg)
	}

	// TELEGRAM_API_URL reaches the fake server and the defaults are applied to the request.
	if _, err := tc.SendText(client.Context(), "42", "hi"); err != nil {
		t.Fatal(err)
	}
	req := f.all()[0]
	if req.Path != "/bot"+token+"/sendMessage" || req.Body["parse_mode"] != "MarkdownV2" ||
		req.Body["disable_web_page_preview"] != true || req.Body["disable_notification"] != true || req.Body["chat_id"] != float64(42) {
		t.Errorf("request = %+v", req)
	}
}

func TestRegisterDefaults(t *testing.T) {
	f := newFake(t, nil)
	client := app(t, env(f, nil))

	cfg := telegram.From(client.Context()).Config()
	if cfg.ParseMode != telegram.ParseModeHTML || cfg.DisablePreview || cfg.DisableNotification || cfg.ChatID != "" ||
		cfg.Timeout != 30*time.Second || cfg.ConnectTimeout != 10*time.Second || cfg.RetryTimes != 3 || cfg.RetrySleep != time.Second {
		t.Errorf("defaults = %v", cfg)
	}
}

func TestRegisterFailsWithoutAToken(t *testing.T) {
	_, err := laravel.New(laravel.Options{
		Packages: []laravel.Package{telegram.New()},
		Env:      config.NewEnv(map[string]string{}),
	})
	if err == nil {
		t.Fatal("expected the application to refuse to start")
	}
	if !strings.Contains(err.Error(), "TELEGRAM_BOT_TOKEN") {
		t.Errorf("error %q does not mention TELEGRAM_BOT_TOKEN", err)
	}
	if !errors.Is(err, telegram.ErrMissingToken) || !errors.Is(err, telegram.ErrInvalidConfig) {
		t.Errorf("error does not wrap the core sentinels: %v", err)
	}
}

func TestRegisterFailsOnInvalidSettings(t *testing.T) {
	f := newFake(t, nil)
	for name, extra := range map[string]map[string]string{
		"parse mode": {"TELEGRAM_PARSE_MODE": "wiki"},
		"proxy":      {"TELEGRAM_PROXY": "::nope"},
		"api url":    {"TELEGRAM_API_URL": "not a url"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := laravel.New(laravel.Options{
				Packages: []laravel.Package{telegram.New()},
				Env:      config.NewEnv(env(f, extra)),
			})
			if !errors.Is(err, telegram.ErrInvalidConfig) {
				t.Errorf("error = %v, want ErrInvalidConfig", err)
			}
		})
	}
}

func TestConfigureFunctionsOverrideTheEnvironment(t *testing.T) {
	f := newFake(t, nil)
	other := newFake(t, nil)

	client := app(t, env(f, nil), func(c *telegram.Config) {
		c.ChatID = "@override"
		c.BaseURL = other.URL
	}, func(c *telegram.Config) { c.DisableNotification = true })

	if _, err := telegram.From(client.Context()).Deliver(client.Context(), "", telegram.NewMessage("hi")); err != nil {
		t.Fatal(err)
	}
	if len(f.all()) != 0 || len(other.all()) != 1 {
		t.Fatalf("base URL override ignored: env server %d, override server %d", len(f.all()), len(other.all()))
	}
	if body := other.all()[0].Body; body["chat_id"] != "@override" || body["disable_notification"] != true {
		t.Errorf("body = %v", body)
	}
}

func TestConfigureCanSupplyTheToken(t *testing.T) {
	f := newFake(t, nil)
	client := app(t, map[string]string{"TELEGRAM_API_URL": f.URL}, func(c *telegram.Config) { c.Token = token })

	if _, err := telegram.From(client.Context()).SendText(client.Context(), "1", "hi"); err != nil {
		t.Fatal(err)
	}
}

func TestRegisterIsRepeatable(t *testing.T) {
	f := newFake(t, nil)
	pkg := telegram.New()

	for range 2 {
		client := laraveltest.New(t, laravel.Options{Packages: []laravel.Package{pkg}}, laraveltest.Env(env(f, nil)))
		if telegram.From(client.Context()) == nil || pkg.Client() == nil {
			t.Fatal("no client after Register")
		}
	}
}

func TestChannelSendsToTheNotifiable(t *testing.T) {
	f := newFake(t, nil)
	client := app(t, env(f, nil))

	if err := notification.Send(client.Context(), invoicePaid{ID: 1}, &user{Name: "Ayşe", Chat: "-1001234567890"}); err != nil {
		t.Fatal(err)
	}

	reqs := f.all()
	if len(reqs) != 1 {
		t.Fatalf("%d requests, want 1", len(reqs))
	}
	body := reqs[0].Body
	if reqs[0].Path != "/bot"+token+"/sendMessage" || body["chat_id"] != float64(-1001234567890) ||
		body["text"] != "<b>Invoice paid</b>" || body["parse_mode"] != "HTML" {
		t.Errorf("request = %+v", reqs[0])
	}
	rm, _ := json.Marshal(body["reply_markup"])
	if string(rm) != `{"inline_keyboard":[[{"text":"View","url":"https://example.com/invoices"}]]}` {
		t.Errorf("reply_markup = %s", rm)
	}
}

func TestChannelSupportsChannelUsernames(t *testing.T) {
	f := newFake(t, nil)
	client := app(t, env(f, nil))

	if err := notification.Send(client.Context(), invoicePaid{}, &user{Chat: "@mychannel"}); err != nil {
		t.Fatal(err)
	}
	if got := f.all()[0].Body["chat_id"]; got != "@mychannel" {
		t.Errorf("chat_id = %#v", got)
	}
}

func TestChannelMessageChatWinsOverTheRoute(t *testing.T) {
	f := newFake(t, nil)
	client := app(t, env(f, map[string]string{"TELEGRAM_CHAT_ID": "@cfg"}))

	if err := notification.Send(client.Context(), invoicePaid{To: "999"}, &user{Chat: "@route"}); err != nil {
		t.Fatal(err)
	}
	if got := f.all()[0].Body["chat_id"]; got != float64(999) {
		t.Errorf("chat_id = %#v, want the message's own recipient", got)
	}
}

func TestChannelDefaultRouteUsesTheConfiguredChat(t *testing.T) {
	f := newFake(t, nil)
	client := app(t, env(f, map[string]string{"TELEGRAM_CHAT_ID": "-100333"}))

	if err := notification.Send(client.Context(), invoicePaid{}, &user{Chat: telegram.DefaultRoute}); err != nil {
		t.Fatal(err)
	}
	if got := f.all()[0].Body["chat_id"]; got != float64(-100333) {
		t.Errorf("chat_id = %#v", got)
	}

	// Without TELEGRAM_CHAT_ID the default route has nowhere to go.
	f2 := newFake(t, nil)
	client2 := app(t, env(f2, nil))
	err := notification.Send(client2.Context(), invoicePaid{}, &user{Chat: telegram.DefaultRoute})
	if !errors.Is(err, telegram.ErrMissingChatID) || len(f2.all()) != 0 {
		t.Errorf("error = %v, requests = %d", err, len(f2.all()))
	}
}

func TestChannelSkipsANotifiableWithoutAChat(t *testing.T) {
	f := newFake(t, nil)
	client := app(t, env(f, map[string]string{"TELEGRAM_CHAT_ID": "@cfg"}))

	if err := notification.Send(client.Context(), invoicePaid{}, &user{Name: "no chat"}); err != nil {
		t.Fatal(err)
	}
	if n := len(f.all()); n != 0 {
		t.Errorf("%d requests for a notifiable without a chat", n)
	}
}

func TestChannelRefusesAnInvalidMessageBeforeSending(t *testing.T) {
	f := newFake(t, nil)
	client := app(t, env(f, nil))

	err := notification.Send(client.Context(), emptyMessage{}, &user{Chat: "1"})
	if !errors.Is(err, telegram.ErrEmptyMessage) {
		t.Errorf("error = %v, want ErrEmptyMessage", err)
	}
	if len(f.all()) != 0 {
		t.Error("an invalid message reached Telegram")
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
		{"bad request", 400, `{"ok":false,"error_code":400,"description":"Bad Request: chat not found"}`, telegram.ErrBadRequest, true},
		{"unauthorized", 401, `{"ok":false,"error_code":401,"description":"Unauthorized"}`, telegram.ErrUnauthorized, true},
		{"bot blocked", 403, `{"ok":false,"error_code":403,"description":"Forbidden: bot was blocked by the user"}`, telegram.ErrForbidden, true},
		{"rate limit", 429, `{"ok":false,"error_code":429,"description":"Too Many Requests","parameters":{"retry_after":0}}`, telegram.ErrRateLimited, false},
		{"server", 500, `{"ok":false,"error_code":500,"description":"Internal Server Error"}`, telegram.ErrServer, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := newFake(t, func(int) (int, string) { return tc.status, tc.body })
			client := app(t, env(f, map[string]string{"TELEGRAM_RETRY_TIMES": "0"}))

			err := notification.Send(client.Context(), invoicePaid{}, &user{Chat: "1"})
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

func TestChannelRetriesRateLimits(t *testing.T) {
	f := newFake(t, func(n int) (int, string) {
		if n == 0 {
			return 429, `{"ok":false,"error_code":429,"description":"Too Many Requests","parameters":{"retry_after":0}}`
		}

		return 200, `{"ok":true,"result":{"message_id":1}}`
	})
	client := app(t, env(f, nil))

	if err := notification.Send(client.Context(), invoicePaid{}, &user{Chat: "1"}); err != nil {
		t.Fatal(err)
	}
	if n := len(f.all()); n != 2 {
		t.Errorf("%d requests, want 2", n)
	}
}

func TestRateLimitExposesRetryAfterThroughTheAdapter(t *testing.T) {
	f := newFake(t, func(int) (int, string) {
		return 429, `{"ok":false,"error_code":429,"description":"Too Many Requests","parameters":{"retry_after":9}}`
	})
	client := app(t, env(f, map[string]string{"TELEGRAM_RETRY_TIMES": "0"}))

	err := notification.Send(client.Context(), invoicePaid{}, &user{Chat: "1"})
	var apiErr *telegram.APIError
	if !errors.As(err, &apiErr) || apiErr.RetryAfter != 9*time.Second {
		t.Fatalf("error = %v", err)
	}
}

func TestFakeRecordsTheMessage(t *testing.T) {
	f := newFake(t, nil)
	client := app(t, env(f, nil))
	sent := notificationtest.New(client)
	u := &user{Chat: "42"}

	if err := notification.Send(client.Context(), invoicePaid{ID: 5}, u); err != nil {
		t.Fatal(err)
	}
	sent.AssertSentTo(u, func(s notificationtest.Sent[invoicePaid]) bool {
		msg, ok := s.Message[telegram.Message]()

		return ok && strings.Contains(msg.Text, "Invoice paid")
	})
	if len(f.all()) != 0 {
		t.Error("the notification fake must not call Telegram")
	}
}

func TestMessageRoundTripsThroughJSON(t *testing.T) {
	in := telegram.NewMessage("<b>Hi</b>").HTML().WithDisablePreview(false).WithSilent(true).WithTo("@chan").
		WithButton("Site", "https://example.com").
		WithButtonRow(telegram.CallbackButton("Yes", "y"), telegram.CallbackButton("No", "n"))

	raw, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	var out telegram.Message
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

var _ telegram.Notifiable = (*user)(nil)
