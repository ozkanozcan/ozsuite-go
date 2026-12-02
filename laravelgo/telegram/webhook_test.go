package telegram_test

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"
	"go.laravel.com/routing"

	"github.com/ozkanozcan/ozsuite-go/laravelgo/telegram"
)

const webhookSecret = "s3cret_Token-1"

const (
	messageUpdate  = `{"update_id":10000,"message":{"message_id":1365,"from":{"id":1111111,"is_bot":false,"first_name":"Ada"},"chat":{"id":1111111,"type":"private"},"date":1441645532,"text":"hello"}}`
	callbackUpdate = `{"update_id":10004,"callback_query":{"id":"4382bfdwdsb323b2d9","from":{"id":1111111,"is_bot":false,"first_name":"Ada"},"message":{"message_id":77,"chat":{"id":-100777,"type":"supergroup"},"date":1441645000},"data":"ack:7"}}`
)

// received records what the webhook function saw.
type received struct {
	mu      sync.Mutex
	updates []telegram.Update
	client  *telegram.Client
	err     error
}

func (r *received) handle(ctx context.Context, u telegram.Update) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.updates = append(r.updates, u)
	r.client = telegram.From(ctx)

	return r.err
}

func (r *received) count() int {
	r.mu.Lock()
	defer r.mu.Unlock()

	return len(r.updates)
}

// webhookApp mounts the webhook on an API route (/api/telegram/webhook) and on
// a Bare route (/telegram/webhook), the two places the README recommends.
func webhookApp(t *testing.T, rec *received, vars map[string]string, opts ...telegram.WebhookOption) *laraveltest.Client {
	t.Helper()

	handler := telegram.Webhook(rec.handle, opts...)

	return laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{telegram.New()},
		Routes: laravel.Routes{
			API:  func(route *routing.Router, _ *config.Config) { route.Post("/telegram/webhook", handler) },
			Bare: func(route *routing.Router, _ *config.Config) { route.Any("/telegram/webhook", handler) },
		},
	}, laraveltest.Env(vars))
}

func webhookEnv(t *testing.T, secret string) map[string]string {
	t.Helper()
	vars := map[string]string{"TELEGRAM_BOT_TOKEN": token, "TELEGRAM_API_URL": newFake(t, nil).URL}
	if secret != "" {
		vars["TELEGRAM_WEBHOOK_SECRET"] = secret
	}

	return vars
}

func TestWebhookRoute(t *testing.T) {
	tests := []struct {
		name       string
		path       string
		secret     string // configured
		header     string // sent, "" means none
		body       string
		wantStatus int
		wantCalled bool
	}{
		{"valid secret on an API route", "/api/telegram/webhook", webhookSecret, webhookSecret, messageUpdate, 200, true},
		{"valid secret on a bare route", "/telegram/webhook", webhookSecret, webhookSecret, callbackUpdate, 200, true},
		{"missing header", "/api/telegram/webhook", webhookSecret, "", messageUpdate, 401, false},
		{"wrong header", "/api/telegram/webhook", webhookSecret, "nope", messageUpdate, 401, false},
		{"no secret configured", "/api/telegram/webhook", "", "anything", messageUpdate, 500, false},
		{"malformed json", "/telegram/webhook", webhookSecret, webhookSecret, `{"update_id":`, 400, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := &received{}
			client := webhookApp(t, rec, webhookEnv(t, tt.secret))
			if tt.header != "" {
				client = client.WithHeader(telegram.SecretTokenHeader, tt.header)
			}

			res := client.PostBody(tt.path, "application/json", []byte(tt.body))

			if res.Status != tt.wantStatus {
				t.Errorf("status = %d, want %d (%s)", res.Status, tt.wantStatus, res.Body)
			}
			if (rec.count() == 1) != tt.wantCalled {
				t.Errorf("fn calls = %d, want called=%v", rec.count(), tt.wantCalled)
			}
		})
	}
}

func TestWebhookDeliversTheUpdateAndTheClient(t *testing.T) {
	rec := &received{}
	client := webhookApp(t, rec, webhookEnv(t, webhookSecret)).WithHeader(telegram.SecretTokenHeader, webhookSecret)

	client.PostBody("/api/telegram/webhook", "application/json", []byte(callbackUpdate)).AssertOK()

	if rec.count() != 1 {
		t.Fatalf("fn calls = %d", rec.count())
	}
	u := rec.updates[0]
	if id, ok := u.ChatID(); u.Kind() != telegram.UpdateCallbackQuery || u.CallbackQuery.Data != "ack:7" || id != -100777 || !ok {
		t.Errorf("update = %+v", u)
	}
	if rec.client == nil || rec.client.Config().Token != token {
		t.Error("From(ctx) did not return the package client inside fn")
	}
}

func TestWebhookFunctionErrorIs500(t *testing.T) {
	rec := &received{err: errors.New("database down")}
	client := webhookApp(t, rec, webhookEnv(t, webhookSecret)).WithHeader(telegram.SecretTokenHeader, webhookSecret)

	res := client.PostBody("/api/telegram/webhook", "application/json", []byte(messageUpdate))

	if res.Status != 500 || rec.count() != 1 {
		t.Errorf("status = %d, calls = %d", res.Status, rec.count())
	}
}

func TestWebhookMethodNotAllowed(t *testing.T) {
	rec := &received{}
	client := webhookApp(t, rec, webhookEnv(t, webhookSecret)).WithHeader(telegram.SecretTokenHeader, webhookSecret)

	res := client.Get("/telegram/webhook")

	if res.Status != http.StatusMethodNotAllowed || rec.count() != 0 {
		t.Errorf("status = %d, calls = %d", res.Status, rec.count())
	}
}

func TestWebhookBodyLimitOption(t *testing.T) {
	rec := &received{}
	client := webhookApp(t, rec, webhookEnv(t, webhookSecret), telegram.WithMaxBodyBytes(40)).
		WithHeader(telegram.SecretTokenHeader, webhookSecret)

	res := client.PostBody("/api/telegram/webhook", "application/json", []byte(messageUpdate))

	if res.Status != http.StatusRequestEntityTooLarge || rec.count() != 0 {
		t.Errorf("status = %d, calls = %d", res.Status, rec.count())
	}
}

func TestWebhookSecretConfiguration(t *testing.T) {
	rec := &received{}
	client := webhookApp(t, rec, webhookEnv(t, webhookSecret))
	if got := telegram.From(client.Context()).Config().Token; got != token {
		t.Errorf("token = %q", got)
	}
	pkg := laravelPackage(t, client)
	if pkg.WebhookSecret() != webhookSecret {
		t.Errorf("WebhookSecret = %q", pkg.WebhookSecret())
	}

	// Optional: no secret is fine at boot, a malformed one is not.
	if got := laravelPackage(t, webhookApp(t, rec, webhookEnv(t, ""))).WebhookSecret(); got != "" {
		t.Errorf("WebhookSecret = %q, want empty", got)
	}
	_, err := laravel.New(laravel.Options{
		Packages: []laravel.Package{telegram.New()},
		Env:      config.NewEnv(map[string]string{"TELEGRAM_BOT_TOKEN": token, "TELEGRAM_WEBHOOK_SECRET": "has space"}),
	})
	if !errors.Is(err, telegram.ErrInvalidConfig) || !errors.Is(err, telegram.ErrInvalidSecret) ||
		!strings.Contains(err.Error(), "TELEGRAM_WEBHOOK_SECRET") {
		t.Errorf("error = %v", err)
	}
}

func laravelPackage(t *testing.T, client *laraveltest.Client) *telegram.Package {
	t.Helper()

	return laravel.ServicesOf[*telegram.Package](client.Context())
}

func TestConfigureFunctionCanSetTheWebhookSecret(t *testing.T) {
	rec := &received{}
	handler := telegram.Webhook(rec.handle)
	client := laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{telegram.New(func(c *telegram.Config) { c.WebhookSecret = "from-code" })},
		Routes:   laravel.Routes{API: func(route *routing.Router, _ *config.Config) { route.Post("/hook", handler) }},
	}, laraveltest.Env(webhookEnv(t, "")))

	client.WithHeader(telegram.SecretTokenHeader, "from-code").
		PostBody("/api/hook", "application/json", []byte(messageUpdate)).AssertOK()

	if rec.count() != 1 {
		t.Errorf("fn calls = %d", rec.count())
	}
}
