package telegram_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"
	"go.laravel.com/routing"

	"github.com/ozkanozcan/ozsuite-go/laravelgo/telegram"
)

func quietLogger() (*slog.Logger, *bytes.Buffer) {
	var buf bytes.Buffer

	return slog.New(slog.NewTextHandler(&buf, nil)), &buf
}

func TestWebhookConfigurableAnswers(t *testing.T) {
	logger, logs := quietLogger()
	opts := []telegram.WebhookOption{
		telegram.WithInvalidSecretStatus(403),
		telegram.WithInvalidSecretJSON(map[string]string{"message": "Forbidden"}),
		telegram.WithAcknowledgeFailures(),
		telegram.WithOKJSON(map[string]bool{"ok": true}),
		telegram.WithWebhookLogger(logger),
	}

	tests := []struct {
		name       string
		path       string
		header     string
		body       string
		fnErr      error
		wantStatus int
		wantBody   string
		wantCalls  int
	}{
		{"wrong secret", "/api/telegram/webhook", "nope", messageUpdate, nil, 403, `{"message":"Forbidden"}`, 0},
		{"missing secret", "/telegram/webhook", "", messageUpdate, nil, 403, `{"message":"Forbidden"}`, 0},
		{"ok", "/api/telegram/webhook", webhookSecret, messageUpdate, nil, 200, `{"ok":true}`, 1},
		{"handler error acknowledged", "/telegram/webhook", webhookSecret, messageUpdate, errors.New("db down"), 200, `{"ok":true}`, 1},
		{"update without update_id acknowledged", "/api/telegram/webhook", webhookSecret, `{"hello":1}`, nil, 200, `{"ok":true}`, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := &received{err: tt.fnErr}
			client := webhookApp(t, rec, webhookEnv(t, webhookSecret), opts...)
			if tt.header != "" {
				client = client.WithHeader(telegram.SecretTokenHeader, tt.header)
			}

			res := client.PostBody(tt.path, "application/json", []byte(tt.body))

			if res.Status != tt.wantStatus || strings.TrimSpace(res.Body) != tt.wantBody || res.Header.Get("Content-Type") != "application/json" {
				t.Errorf("status %d body %q type %q", res.Status, res.Body, res.Header.Get("Content-Type"))
			}
			if rec.count() != tt.wantCalls {
				t.Errorf("fn calls = %d, want %d", rec.count(), tt.wantCalls)
			}
		})
	}

	if out := logs.String(); strings.Contains(out, webhookSecret) || strings.Contains(out, token) || strings.Contains(out, "nope") {
		t.Errorf("log leaks: %s", out)
	}
}

// handleApp mounts WebhookHandler with route.Handle, so Laravel Go does not
// parse the body before the secret is checked.
func handleApp(t *testing.T, rec *received, vars map[string]string, opts ...telegram.WebhookOption) *laraveltest.Client {
	t.Helper()

	handler := telegram.WebhookHandler(rec.handle, opts...)

	return laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{telegram.New()},
		Routes: laravel.Routes{
			API: func(route *routing.Router, _ *config.Config) { route.Handle("POST /telegram/webhook", handler) },
		},
	}, laraveltest.Env(vars))
}

func TestWebhookHandlerChecksTheSecretBeforeTheBody(t *testing.T) {
	logger, logs := quietLogger()
	opts := []telegram.WebhookOption{
		telegram.WithInvalidSecretStatus(403),
		telegram.WithInvalidSecretJSON(map[string]string{"message": "Forbidden"}),
		telegram.WithAcknowledgeFailures(),
		telegram.WithOKJSON(map[string]bool{"ok": true}),
		telegram.WithWebhookLogger(logger),
	}

	tests := []struct {
		name       string
		header     string
		body       string
		fnErr      error
		wantStatus int
		wantBody   string
		wantCalls  int
	}{
		{"wrong secret, malformed body", "nope", `{"update_id":`, nil, 403, `{"message":"Forbidden"}`, 0},
		{"missing secret, malformed body", "", `not json at all`, nil, 403, `{"message":"Forbidden"}`, 0},
		{"wrong secret, valid body", "nope", messageUpdate, nil, 403, `{"message":"Forbidden"}`, 0},
		{"ok", webhookSecret, messageUpdate, nil, 200, `{"ok":true}`, 1},
		{"handler error acknowledged", webhookSecret, messageUpdate, errors.New("db down"), 200, `{"ok":true}`, 1},
		{"malformed body acknowledged", webhookSecret, `{"update_id":`, nil, 200, `{"ok":true}`, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := &received{err: tt.fnErr}
			client := handleApp(t, rec, webhookEnv(t, webhookSecret), opts...)
			if tt.header != "" {
				client = client.WithHeader(telegram.SecretTokenHeader, tt.header)
			}

			res := client.PostBody("/api/telegram/webhook", "application/json", []byte(tt.body))

			if res.Status != tt.wantStatus || strings.TrimSpace(res.Body) != tt.wantBody {
				t.Errorf("status %d body %q", res.Status, res.Body)
			}
			if rec.count() != tt.wantCalls {
				t.Errorf("fn calls = %d, want %d", rec.count(), tt.wantCalls)
			}
		})
	}
	if out := logs.String(); strings.Contains(out, webhookSecret) || strings.Contains(out, token) || strings.Contains(out, "nope") {
		t.Errorf("log leaks: %s", out)
	}

	// Defaults, and the From(ctx) client inside fn.
	rec := &received{}
	client := handleApp(t, rec, webhookEnv(t, webhookSecret))
	if res := client.WithHeader(telegram.SecretTokenHeader, "nope").PostBody("/api/telegram/webhook", "application/json", []byte(`{broken`)); res.Status != 401 || strings.TrimSpace(res.Body) != "unauthorized" {
		t.Errorf("default refusal: %d %q", res.Status, res.Body)
	}
	client.WithHeader(telegram.SecretTokenHeader, webhookSecret).PostBody("/api/telegram/webhook", "application/json", []byte(messageUpdate)).AssertOK()
	if rec.count() != 1 || rec.client == nil || rec.client.Config().Token != token {
		t.Error("fn was not called with the package client in its context")
	}

	// No secret configured: 500, fn never runs.
	rec = &received{}
	res := handleApp(t, rec, webhookEnv(t, "")).WithHeader(telegram.SecretTokenHeader, "x").PostBody("/api/telegram/webhook", "application/json", []byte(messageUpdate))
	if res.Status != 500 || rec.count() != 0 {
		t.Errorf("no secret: %d, calls %d", res.Status, rec.count())
	}
}

func TestWebhookDefaultAnswersUnchanged(t *testing.T) {
	rec := &received{}
	client := webhookApp(t, rec, webhookEnv(t, webhookSecret))

	res := client.WithHeader(telegram.SecretTokenHeader, "nope").PostBody("/api/telegram/webhook", "application/json", []byte(messageUpdate))
	if res.Status != 401 || strings.TrimSpace(res.Body) != "unauthorized" {
		t.Errorf("status %d body %q", res.Status, res.Body)
	}
}

func TestWebhookWithoutASecretStays500WithOptions(t *testing.T) {
	logger, _ := quietLogger()
	rec := &received{}
	client := webhookApp(t, rec, webhookEnv(t, ""),
		telegram.WithInvalidSecretStatus(403), telegram.WithAcknowledgeFailures(), telegram.WithWebhookLogger(logger))

	res := client.WithHeader(telegram.SecretTokenHeader, "anything").PostBody("/api/telegram/webhook", "application/json", []byte(messageUpdate))
	if res.Status != 500 || rec.count() != 0 {
		t.Errorf("status %d calls %d", res.Status, rec.count())
	}
}

func TestRequestRawThroughTheAdapter(t *testing.T) {
	f := newFake(t, func(int) (int, string) {
		return 429, `{"ok":false,"error_code":429,"description":"Too Many Requests","parameters":{"retry_after":9}}`
	})
	client := app(t, env(f, map[string]string{"TELEGRAM_RETRY_TIMES": "0"}))

	var resp *telegram.APIResponse
	resp, err := telegram.From(client.Context()).RequestRaw(context.Background(), "sendMessage", map[string]any{"chat_id": 1})
	if err != nil {
		t.Fatal(err)
	}
	if d, ok := resp.RetryAfter(); resp.OK || resp.Status != 429 || !ok || d.Seconds() != 9 {
		t.Errorf("resp = %+v", resp)
	}
	var apiErr *telegram.APIError
	if !errors.As(resp.Err(), &apiErr) || !errors.Is(resp.Err(), telegram.ErrRateLimited) {
		t.Errorf("Err = %v", resp.Err())
	}
	out, _ := json.Marshal(resp)
	if !strings.Contains(string(out), `"error_code":429`) || strings.Contains(string(out), "Status") {
		t.Errorf("json = %s", out)
	}
}

// TestWebhookPostRouteParsesTheBodyFirst pins the framework behavior the README
// documents: route.Post parses a JSON body before the route function runs.
func TestWebhookPostRouteParsesTheBodyFirst(t *testing.T) {
	rec := &received{}
	res := webhookApp(t, rec, webhookEnv(t, webhookSecret)).WithHeader(telegram.SecretTokenHeader, "nope").
		PostBody("/api/telegram/webhook", "application/json", []byte(`{broken`))
	if res.Status != 400 || rec.count() != 0 {
		t.Errorf("status %d calls %d", res.Status, rec.count())
	}
}
