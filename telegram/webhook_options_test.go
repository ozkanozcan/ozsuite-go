package telegram_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ozkanozcan/ozsuite-go/telegram"
)

const validUpdate = `{"update_id":7,"message":{"message_id":1,"chat":{"id":5,"type":"private"},"date":1,"text":"hi"}}`

type hookResult struct {
	status int
	body   string
	ctype  string
	calls  int
}

// hit posts body to a handler built with opts. header is the secret sent ("" sends none).
func hit(t *testing.T, handlerSecret, header, method, body string, fnErr error, opts ...telegram.WebhookOption) hookResult {
	t.Helper()

	var res hookResult
	h := telegram.NewWebhookHandler(handlerSecret, func(context.Context, telegram.Update) error {
		res.calls++

		return fnErr
	}, opts...)

	req := httptest.NewRequest(method, "/hook", strings.NewReader(body))
	if header != "" {
		req.Header.Set(telegram.SecretTokenHeader, header)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	res.status, res.body, res.ctype = rec.Code, rec.Body.String(), rec.Header().Get("Content-Type")

	return res
}

func TestWebhookDefaultsUnchanged(t *testing.T) {
	if r := hit(t, secret, "wrong", "POST", validUpdate, nil); r.status != 401 || strings.TrimSpace(r.body) != "unauthorized" || r.calls != 0 {
		t.Errorf("wrong secret = %+v", r)
	}
	if r := hit(t, secret, secret, "POST", validUpdate, errors.New("boom")); r.status != 500 {
		t.Errorf("fn error = %+v", r)
	}
	if r := hit(t, secret, secret, "POST", validUpdate, nil); r.status != 200 || r.body != "" {
		t.Errorf("ok = %+v", r)
	}
}

func TestWebhookInvalidSecretStatus(t *testing.T) {
	tests := []struct {
		code int
		want int
	}{
		{403, 403}, {400, 400}, {599, 599}, {418, 418},
		{399, 401}, {600, 401}, {200, 401}, {0, 401}, {-1, 401}, {302, 401},
	}
	for _, tt := range tests {
		r := hit(t, secret, "wrong", "POST", validUpdate, nil, telegram.WithInvalidSecretStatus(tt.code))
		if r.status != tt.want || r.calls != 0 {
			t.Errorf("WithInvalidSecretStatus(%d): status %d, want %d", tt.code, r.status, tt.want)
		}
		if r.ctype == "application/json" {
			t.Errorf("code %d: body must stay plain text without WithInvalidSecretJSON", tt.code)
		}
	}

	// Missing header gets the same answer as a wrong one.
	if r := hit(t, secret, "", "POST", validUpdate, nil, telegram.WithInvalidSecretStatus(403)); r.status != 403 {
		t.Errorf("missing header = %+v", r)
	}
}

func TestWebhookInvalidSecretJSON(t *testing.T) {
	r := hit(t, secret, "wrong", "POST", validUpdate, nil, telegram.WithInvalidSecretJSON(map[string]string{"message": "Forbidden"}))
	if r.status != 401 || r.ctype != "application/json" || r.body != `{"message":"Forbidden"}` {
		t.Errorf("got %+v", r)
	}

	// Ignored values keep the plain text answer.
	for name, v := range map[string]any{"nil": nil, "unencodable": make(chan int)} {
		r := hit(t, secret, "wrong", "POST", validUpdate, nil, telegram.WithInvalidSecretJSON(v))
		if r.status != 401 || strings.TrimSpace(r.body) != "unauthorized" {
			t.Errorf("%s: %+v", name, r)
		}
	}
}

func TestWebhookOKJSON(t *testing.T) {
	r := hit(t, secret, secret, "POST", validUpdate, nil, telegram.WithOKJSON(map[string]bool{"ok": true}))
	if r.status != 200 || r.ctype != "application/json" || r.body != `{"ok":true}` {
		t.Errorf("got %+v", r)
	}

	// The OK body does not leak into error answers.
	r = hit(t, secret, secret, "POST", validUpdate, errors.New("x"), telegram.WithOKJSON(map[string]bool{"ok": true}))
	if r.status != 500 || strings.Contains(r.body, `"ok"`) {
		t.Errorf("error answer = %+v", r)
	}
}

func TestWebhookAcknowledgeFailures(t *testing.T) {
	small := telegram.WithMaxBodyBytes(16)
	boom := errors.New("boom")

	tests := []struct {
		name      string
		secret    string // handler secret
		header    string
		method    string
		body      string
		fnErr     error
		opts      []telegram.WebhookOption
		want      int
		wantCalls int
	}{
		{"handler error acknowledged", secret, secret, "POST", validUpdate, boom, nil, 200, 1},
		{"oversize body acknowledged", secret, secret, "POST", validUpdate, nil, []telegram.WebhookOption{small}, 200, 0},
		{"malformed body acknowledged", secret, secret, "POST", `{not json`, nil, nil, 200, 0},
		{"no update_id acknowledged", secret, secret, "POST", `{"hello":1}`, nil, nil, 200, 0},
		{"wrong secret still refused", secret, "wrong", "POST", validUpdate, nil, nil, 401, 0},
		{"missing secret still refused", secret, "", "POST", validUpdate, nil, nil, 401, 0},
		{"wrong secret with bad body refused", secret, "wrong", "POST", `{not json`, nil, nil, 401, 0},
		{"wrong method still refused", secret, secret, "GET", "", nil, nil, 405, 0},
		{"unconfigured secret still 500", "", secret, "POST", validUpdate, nil, nil, 500, 0},
		{"success is 200", secret, secret, "POST", validUpdate, nil, nil, 200, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer
			opts := append([]telegram.WebhookOption{
				telegram.WithAcknowledgeFailures(),
				telegram.WithWebhookLogger(slog.New(slog.NewTextHandler(&buf, nil))),
			}, tt.opts...)

			r := hit(t, tt.secret, tt.header, tt.method, tt.body, tt.fnErr, opts...)
			if r.status != tt.want || r.calls != tt.wantCalls {
				t.Errorf("status %d calls %d, want %d and %d", r.status, r.calls, tt.want, tt.wantCalls)
			}
		})
	}
}

func TestWebhookAcknowledgeIsOffByDefault(t *testing.T) {
	if r := hit(t, secret, secret, "POST", `{not json`, nil); r.status != 400 {
		t.Errorf("bad body = %d", r.status)
	}
	if r := hit(t, secret, secret, "POST", validUpdate, nil, telegram.WithMaxBodyBytes(16)); r.status != 413 {
		t.Errorf("big body = %d", r.status)
	}
}

func TestWebhookCombinedOptions(t *testing.T) {
	opts := []telegram.WebhookOption{
		telegram.WithInvalidSecretStatus(403),
		telegram.WithInvalidSecretJSON(map[string]string{"message": "Forbidden"}),
		telegram.WithAcknowledgeFailures(),
		telegram.WithOKJSON(map[string]bool{"ok": true}),
		telegram.WithMaxBodyBytes(64),
	}

	tests := []struct {
		name         string
		header, body string
		fnErr        error
		wantStatus   int
		wantBody     string
	}{
		{"wrong secret", "wrong", validUpdate, nil, 403, `{"message":"Forbidden"}`},
		{"wrong secret, junk body", "wrong", `{junk`, nil, 403, `{"message":"Forbidden"}`},
		{"ok", secret, `{"update_id":1}`, nil, 200, `{"ok":true}`},
		{"handler error", secret, `{"update_id":1}`, errors.New("x"), 200, `{"ok":true}`},
		{"junk body", secret, `{junk`, nil, 200, `{"ok":true}`},
		{"oversize body", secret, `{"update_id":1,"pad":"` + strings.Repeat("a", 100) + `"}`, nil, 200, `{"ok":true}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := hit(t, secret, tt.header, "POST", tt.body, tt.fnErr, append(opts, telegram.WithWebhookLogger(quietLogger()))...)
			if r.status != tt.wantStatus || r.body != tt.wantBody || r.ctype != "application/json" {
				t.Errorf("got %+v", r)
			}
		})
	}
}

// TestWebhookChecksSecretBeforeReadingBody proves a caller without the secret
// never makes the handler read the body.
func TestWebhookChecksSecretBeforeReadingBody(t *testing.T) {
	for _, opts := range [][]telegram.WebhookOption{nil, {telegram.WithAcknowledgeFailures(), telegram.WithWebhookLogger(quietLogger())}} {
		body := &readCounter{}
		h := telegram.NewWebhookHandler(secret, func(context.Context, telegram.Update) error { return nil }, opts...)
		req := httptest.NewRequest("POST", "/hook", body)
		req.Header.Set(telegram.SecretTokenHeader, "wrong")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		if rec.Code != 401 || body.reads != 0 {
			t.Errorf("status %d, body read %d times", rec.Code, body.reads)
		}
	}
}

type readCounter struct{ reads int }

func (r *readCounter) Read([]byte) (int, error) {
	r.reads++

	return 0, errors.New("must not be read")
}

func quietLogger() *slog.Logger { return slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil)) }

// TestWebhookLogsNeverLeak runs every acknowledged failure with debug logging
// on, including a handler error that echoes the secret, and checks the output.
func TestWebhookLogsNeverLeak(t *testing.T) {
	const (
		wrongSecret = "attacker-guess-7"
		bodyMarker  = "PRIVATE-BODY-MARKER"
	)
	var buf bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug}))
	opts := []telegram.WebhookOption{telegram.WithAcknowledgeFailures(), telegram.WithWebhookLogger(logger), telegram.WithMaxBodyBytes(200)}

	hit(t, secret, secret, "POST", `{"update_id":9,"text":"`+bodyMarker+`"}`, errors.New("failed with "+secret+" and "+token), opts...)
	hit(t, secret, secret, "POST", `{broken `+bodyMarker, nil, opts...)
	hit(t, secret, secret, "POST", `{"update_id":9,"pad":"`+bodyMarker+strings.Repeat("a", 300)+`"}`, nil, opts...)
	hit(t, secret, wrongSecret, "POST", `{"update_id":9}`, nil, opts...)

	out := buf.String()
	if !strings.Contains(out, "update_id=9") || !strings.Contains(out, "answering 200") {
		t.Fatalf("expected log lines, got %q", out)
	}
	for _, leak := range []string{secret, wrongSecret, bodyMarker} {
		if strings.Contains(out, leak) {
			t.Errorf("log leaks %q: %s", leak, out)
		}
	}
}

func TestWebhookUnconfiguredSecretIsAlways500(t *testing.T) {
	combos := [][]telegram.WebhookOption{
		nil,
		{telegram.WithInvalidSecretStatus(403), telegram.WithInvalidSecretJSON(map[string]string{"a": "b"})},
		{telegram.WithAcknowledgeFailures(), telegram.WithOKJSON(true), telegram.WithWebhookLogger(quietLogger())},
	}
	for _, opts := range combos {
		r := hit(t, "", secret, "POST", validUpdate, nil, opts...)
		if r.status != http.StatusInternalServerError || r.calls != 0 || r.ctype == "application/json" {
			t.Errorf("got %+v", r)
		}
	}
}

func TestWebhookWrongMethodIsAlways405(t *testing.T) {
	r := hit(t, secret, "wrong", "GET", "", nil, telegram.WithInvalidSecretStatus(403), telegram.WithAcknowledgeFailures(), telegram.WithWebhookLogger(quietLogger()))
	if r.status != 405 {
		t.Errorf("status = %d", r.status)
	}
}
