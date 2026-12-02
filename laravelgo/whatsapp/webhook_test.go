package whatsapp_test

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"
	"go.laravel.com/routing"

	"github.com/ozkanozcan/ozsuite-go/laravelgo/whatsapp"
)

const (
	verifyToken = "my-verify-token"
	appSecret   = "my-app-secret"

	textNotification   = `{"object":"whatsapp_business_account","entry":[{"id":"102290129340398","changes":[{"field":"messages","value":{"messaging_product":"whatsapp","metadata":{"display_phone_number":"15550783881","phone_number_id":"106540352242922"},"contacts":[{"profile":{"name":"Sheena Nelson"},"wa_id":"16315551181"}],"messages":[{"from":"16315551181","id":"wamid.ABGG","timestamp":"1504902988","text":{"body":"this is a text message"},"type":"text"}]}}]}]}`
	statusNotification = `{"object":"whatsapp_business_account","entry":[{"id":"1","changes":[{"field":"messages","value":{"messaging_product":"whatsapp","metadata":{"display_phone_number":"15550783881","phone_number_id":"106540352242922"},"statuses":[{"id":"wamid.f1","status":"failed","timestamp":"1504902998","recipient_id":"16315551181","errors":[{"code":131047,"title":"Re-engagement message"}]}]}}]}]}`
)

func sign(body, secret string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(body))

	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

type received struct {
	mu    sync.Mutex
	hooks []whatsapp.Webhook
}

func (r *received) record(_ context.Context, w whatsapp.Webhook) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.hooks = append(r.hooks, w)

	return nil
}

func (r *received) count() int {
	r.mu.Lock()
	defer r.mu.Unlock()

	return len(r.hooks)
}

// webhookApp installs the package and registers both handlers the way the
// README shows, under routes/api.go.
func webhookApp(t *testing.T, vars map[string]string, fn func(context.Context, whatsapp.Webhook) error, opts ...whatsapp.WebhookOption) *laraveltest.Client {
	t.Helper()

	all := map[string]string{
		"WHATSAPP_PHONE_NUMBER_ID": "1234567890",
		"WHATSAPP_ACCESS_TOKEN":    token,
	}
	for k, v := range vars {
		all[k] = v
	}

	return laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{whatsapp.New()},
		Routes: laravel.Routes{API: func(route *routing.Router, _ *config.Config) {
			route.Get("/whatsapp/webhook", whatsapp.WebhookVerify())
			route.Post("/whatsapp/webhook", whatsapp.WebhookReceive(fn, opts...))
		}},
	}, laraveltest.Env(all))
}

func secrets() map[string]string {
	return map[string]string{"WHATSAPP_VERIFY_TOKEN": verifyToken, "WHATSAPP_APP_SECRET": appSecret}
}

func TestWebhookVerify(t *testing.T) {
	tests := []struct {
		name   string
		vars   map[string]string
		query  string
		status int
		body   string
	}{
		{"valid", secrets(), "hub.mode=subscribe&hub.verify_token=" + verifyToken + "&hub.challenge=1158201444", 200, "1158201444"},
		{"bad token", secrets(), "hub.mode=subscribe&hub.verify_token=wrong&hub.challenge=1158201444", 403, ""},
		{"no token in the query", secrets(), "hub.mode=subscribe&hub.challenge=1158201444", 403, ""},
		{"not a subscribe request", secrets(), "hub.verify_token=" + verifyToken + "&hub.challenge=1", 400, ""},
		{"token not configured", map[string]string{"WHATSAPP_APP_SECRET": appSecret}, "hub.mode=subscribe&hub.verify_token=&hub.challenge=1", 500, ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			res := webhookApp(t, tc.vars, nil).Get("/api/whatsapp/webhook?" + tc.query)
			if res.Status != tc.status {
				t.Fatalf("status = %d, want %d (%s)", res.Status, tc.status, res.Body)
			}
			if tc.status == 200 && res.Body != tc.body {
				t.Errorf("body = %q, want %q", res.Body, tc.body)
			}
			if strings.Contains(res.Body, verifyToken) {
				t.Error("response leaks the verify token")
			}
		})
	}
}

func TestWebhookReceive(t *testing.T) {
	failing := func(context.Context, whatsapp.Webhook) error { return errors.New("queue is down") }
	tests := []struct {
		name       string
		vars       map[string]string
		body       string
		header     string
		fn         func(context.Context, whatsapp.Webhook) error
		opts       []whatsapp.WebhookOption
		status     int
		wantCalled bool
	}{
		{"valid message", secrets(), textNotification, sign(textNotification, appSecret), nil, nil, 200, true},
		{"valid status", secrets(), statusNotification, sign(statusNotification, appSecret), nil, nil, 200, true},
		{"invalid signature", secrets(), textNotification, sign(textNotification, "other"), nil, nil, 401, false},
		{"missing signature", secrets(), textNotification, "", nil, nil, 401, false},
		{"wrong prefix", secrets(), textNotification, "sha1=" + strings.TrimPrefix(sign(textNotification, appSecret), "sha256="), nil, nil, 401, false},
		{"app secret not configured", map[string]string{"WHATSAPP_VERIFY_TOKEN": verifyToken}, textNotification, sign(textNotification, ""), nil, nil, 500, false},
		{"signed but not json", secrets(), "not json", sign("not json", appSecret), nil, nil, 400, false},
		{"callback error is retried by Meta", secrets(), textNotification, sign(textNotification, appSecret), failing, nil, 500, true},
		{"oversize body", secrets(), textNotification, sign(textNotification, appSecret), nil, []whatsapp.WebhookOption{whatsapp.WithMaxBodyBytes(16)}, 413, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := &received{}
			fn := tc.fn
			if fn == nil {
				fn = got.record
			} else {
				inner := fn
				fn = func(ctx context.Context, w whatsapp.Webhook) error {
					_ = got.record(ctx, w)

					return inner(ctx, w)
				}
			}

			client := webhookApp(t, tc.vars, fn, tc.opts...)
			if tc.header != "" {
				client = client.WithHeader(whatsapp.SignatureHeader, tc.header)
			}
			res := client.PostBody("/api/whatsapp/webhook", "application/json", []byte(tc.body))

			if res.Status != tc.status {
				t.Fatalf("status = %d, want %d (%s)", res.Status, tc.status, res.Body)
			}
			if (got.count() == 1) != tc.wantCalled {
				t.Errorf("callback calls = %d, want called = %v", got.count(), tc.wantCalled)
			}
		})
	}
}

func TestWebhookReceiveDeliversTypedData(t *testing.T) {
	got := &received{}
	client := webhookApp(t, secrets(), got.record).WithHeader(whatsapp.SignatureHeader, sign(textNotification, appSecret))

	client.PostBody("/api/whatsapp/webhook", "application/json", []byte(textNotification)).AssertOK()

	if got.count() != 1 {
		t.Fatalf("calls = %d", got.count())
	}
	msgs := got.hooks[0].Messages()
	if len(msgs) != 1 {
		t.Fatalf("messages = %d", len(msgs))
	}
	m := msgs[0]
	if m.ID != "wamid.ABGG" || m.Content() != "this is a text message" || m.ContactName != "Sheena Nelson" || m.PhoneNumberID != "106540352242922" {
		t.Errorf("message = %+v", m)
	}
}

func TestWebhookReceiveFailedStatusExposesAPIError(t *testing.T) {
	var apiErr *whatsapp.APIError
	client := webhookApp(t, secrets(), func(_ context.Context, w whatsapp.Webhook) error {
		for _, s := range w.Statuses() {
			if s.Status == whatsapp.StatusFailed {
				apiErr = s.Err()
			}
		}

		return nil
	}).WithHeader(whatsapp.SignatureHeader, sign(statusNotification, appSecret))

	client.PostBody("/api/whatsapp/webhook", "application/json", []byte(statusNotification)).AssertOK()

	if apiErr == nil || !errors.Is(apiErr, whatsapp.ErrOutsideWindow) {
		t.Errorf("err = %v", apiErr)
	}
}

func TestWebhookReceiveRequiresPOST(t *testing.T) {
	client := webhookApp(t, secrets(), nil)
	if res := client.Post("/api/whatsapp/webhook", nil); res.Status != 401 {
		t.Errorf("unsigned form post = %d, want 401", res.Status)
	}
}

func TestWebhookEnvironmentAndRedaction(t *testing.T) {
	var cfg whatsapp.Config
	client := laraveltest.New(t, laravel.Options{Packages: []laravel.Package{whatsapp.New(func(c *whatsapp.Config) { cfg = *c })}},
		laraveltest.Env(map[string]string{
			"WHATSAPP_PHONE_NUMBER_ID": "1", "WHATSAPP_ACCESS_TOKEN": token,
			"WHATSAPP_VERIFY_TOKEN": " " + verifyToken + " ", "WHATSAPP_APP_SECRET": appSecret,
		}))
	_ = client

	if cfg.VerifyToken != verifyToken || cfg.AppSecret != appSecret {
		t.Errorf("secrets not read from the environment")
	}
	for _, text := range []string{cfg.String(), fmt.Sprintf("%v %+v %#v", cfg, cfg, cfg)} {
		for _, secret := range []string{verifyToken, appSecret, token} {
			if strings.Contains(text, secret) {
				t.Errorf("secret leaked: %s", text)
			}
		}
	}
}

func TestWebhookSecretsAreOptionalAtRegister(t *testing.T) {
	// The package still registers without webhook settings; the handlers refuse at request time.
	webhookApp(t, nil, nil).Get("/api/whatsapp/webhook?hub.mode=subscribe&hub.verify_token=x&hub.challenge=1").AssertStatus(http.StatusInternalServerError)
}

func TestReExportedWebhookHelpers(t *testing.T) {
	hook, err := whatsapp.ParseWebhook([]byte(textNotification))
	if err != nil || len(hook.Messages()) != 1 {
		t.Fatalf("ParseWebhook: %v", err)
	}
	if err := whatsapp.VerifySignature([]byte(textNotification), sign(textNotification, appSecret), appSecret); err != nil {
		t.Errorf("VerifySignature: %v", err)
	}
	if err := whatsapp.VerifySignature([]byte(textNotification), "", appSecret); !errors.Is(err, whatsapp.ErrInvalidSignature) {
		t.Errorf("VerifySignature err = %v", err)
	}
	if err := whatsapp.VerifySignature(nil, "", ""); !errors.Is(err, whatsapp.ErrMissingAppSecret) {
		t.Errorf("err = %v", err)
	}
}
