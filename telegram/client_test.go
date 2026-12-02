package telegram_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ozkanozcan/ozsuite-go/telegram"
)

const okReply = `{"ok":true,"result":{"message_id":42,"chat":{"id":123}}}`

func TestSendMessageRequestShape(t *testing.T) {
	f := newFake(t)
	client := newClient(t, f)

	sent, err := client.SendMessage(context.Background(), "123", telegram.NewMessage("Hello"))
	if err != nil {
		t.Fatal(err)
	}
	if sent.MessageID != 42 || sent.ChatID != 123 || len(sent.Raw) == 0 {
		t.Errorf("sent = %+v", sent)
	}

	req := f.last(t)
	if req.Method != "POST" || req.Path != "/bot"+token+"/sendMessage" {
		t.Errorf("request = %s %s", req.Method, req.Path)
	}
	if ct := req.Header.Get("Content-Type"); ct != "application/json" {
		t.Errorf("Content-Type = %q", ct)
	}
	if req.Header.Get("Authorization") != "" {
		t.Error("the token belongs in the path, not in a header")
	}
	if len(req.Body) != 2 || req.Body["text"] != "Hello" || req.Body["chat_id"] != float64(123) {
		t.Errorf("body = %v", req.Body)
	}
}

func TestSendMessageChatIDTypes(t *testing.T) {
	tests := []struct {
		chat string
		want any
	}{
		{"123", float64(123)},
		{"-1001234567890", float64(-1001234567890)},
		{"@channel", "@channel"},
		{" 42 ", float64(42)},
	}
	for _, tc := range tests {
		t.Run(tc.chat, func(t *testing.T) {
			f := newFake(t)
			if _, err := newClient(t, f).SendText(context.Background(), tc.chat, "x"); err != nil {
				t.Fatal(err)
			}
			if got := f.last(t).Body["chat_id"]; got != tc.want {
				t.Errorf("chat_id = %#v, want %#v", got, tc.want)
			}
		})
	}
}

func TestSendMessageDefaults(t *testing.T) {
	tests := []struct {
		name   string
		cfg    func(*telegram.Config)
		msg    telegram.Message
		wantPM any
		want   map[string]any
	}{
		{"no defaults", nil, telegram.NewMessage("x"), nil, map[string]any{}},
		{"config parse mode", func(c *telegram.Config) { c.ParseMode = telegram.ParseModeMarkdownV2 }, telegram.NewMessage("x"), "MarkdownV2", map[string]any{}},
		{"config parse mode case-normalized", func(c *telegram.Config) { c.ParseMode = "html" }, telegram.NewMessage("x"), "HTML", map[string]any{}},
		{"message parse mode wins", func(c *telegram.Config) { c.ParseMode = telegram.ParseModeHTML }, telegram.NewMessage("x").Markdown(), "Markdown", map[string]any{}},
		{"config preview and silent", func(c *telegram.Config) { c.DisablePreview, c.DisableNotification = true, true }, telegram.NewMessage("x"), nil,
			map[string]any{"disable_web_page_preview": true, "disable_notification": true}},
		{"explicit false beats config", func(c *telegram.Config) { c.DisablePreview, c.DisableNotification = true, true },
			telegram.NewMessage("x").WithDisablePreview(false).WithSilent(false), nil,
			map[string]any{"disable_web_page_preview": false, "disable_notification": false}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := newFake(t)
			var mutate []func(*telegram.Config)
			if tc.cfg != nil {
				mutate = append(mutate, tc.cfg)
			}
			if _, err := newClient(t, f, mutate...).SendMessage(context.Background(), "1", tc.msg); err != nil {
				t.Fatal(err)
			}
			body := f.last(t).Body
			if body["parse_mode"] != tc.wantPM {
				t.Errorf("parse_mode = %v, want %v", body["parse_mode"], tc.wantPM)
			}
			for k, v := range tc.want {
				if body[k] != v {
					t.Errorf("%s = %v, want %v", k, body[k], v)
				}
			}
		})
	}
}

func TestSendMessageKeyboardIsReplyMarkup(t *testing.T) {
	f := newFake(t)
	msg := telegram.NewMessage("x").WithButton("Site", "https://example.com").WithCallbackButton("Ack", "ack")
	if _, err := newClient(t, f).SendMessage(context.Background(), "1", msg); err != nil {
		t.Fatal(err)
	}

	rm, _ := f.last(t).Body["reply_markup"].(map[string]any)
	rows, _ := rm["inline_keyboard"].([]any)
	if len(rows) != 2 {
		t.Fatalf("reply_markup = %v", rm)
	}
	first := rows[0].([]any)[0].(map[string]any)
	second := rows[1].([]any)[0].(map[string]any)
	if first["text"] != "Site" || first["url"] != "https://example.com" || second["callback_data"] != "ack" {
		t.Errorf("rows = %v", rows)
	}
	if _, has := first["callback_data"]; has {
		t.Error("a URL button must not carry callback_data")
	}
}

func TestSendMessageValidatesLocally(t *testing.T) {
	f := newFake(t)
	client := newClient(t, f)
	ctx := context.Background()

	if _, err := client.SendMessage(ctx, "1", telegram.Message{}); !errors.Is(err, telegram.ErrEmptyMessage) {
		t.Errorf("empty text: %v", err)
	}
	if _, err := client.SendMessage(ctx, " ", telegram.NewMessage("x")); !errors.Is(err, telegram.ErrMissingChatID) {
		t.Errorf("empty chat: %v", err)
	}
	if _, err := client.SendMessage(ctx, "1", telegram.NewMessage(strings.Repeat("a", 4097))); !errors.Is(err, telegram.ErrMessageTooLong) {
		t.Errorf("long text: %v", err)
	}
	if f.count() != 0 {
		t.Errorf("%d requests for locally invalid input", f.count())
	}
}

func TestResolveChatIDAndDeliver(t *testing.T) {
	tests := []struct {
		name, msgTo, route, cfgChat, want string
	}{
		{"message beats route and config", "@msg", "@route", "@cfg", "@msg"},
		{"route beats config", "", "@route", "@cfg", "@route"},
		{"numeric route", "", "222", "@cfg", "222"},
		{"config only", "", "", "-100333", "-100333"},
		{"blank values are skipped", "  ", " ", "@cfg", "@cfg"},
		{"nothing", "", "", "", ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := newFake(t)
			client := newClient(t, f, func(c *telegram.Config) { c.ChatID = tc.cfgChat })
			msg := telegram.NewMessage("hi").WithTo(tc.msgTo)

			got, err := client.ResolveChatID(tc.route, msg)
			if tc.want == "" {
				if !errors.Is(err, telegram.ErrMissingChatID) {
					t.Fatalf("err = %v", err)
				}
				if _, err := client.Deliver(context.Background(), tc.route, msg); !errors.Is(err, telegram.ErrMissingChatID) || f.count() != 0 {
					t.Errorf("Deliver without chat: err %v, requests %d", err, f.count())
				}

				return
			}
			if err != nil || got != tc.want {
				t.Fatalf("ResolveChatID = %q, %v", got, err)
			}
			if _, err := client.Deliver(context.Background(), tc.route, msg); err != nil {
				t.Fatal(err)
			}
			var sent string
			switch v := f.last(t).Body["chat_id"].(type) {
			case float64:
				sent = fmt.Sprintf("%.0f", v)
			case string:
				sent = v
			}
			if sent != tc.want {
				t.Errorf("request chat_id = %q, want %q", sent, tc.want)
			}
		})
	}
}

func TestPhotoAndDocument(t *testing.T) {
	tests := []struct {
		name   string
		call   func(*telegram.Client) error
		path   string
		want   map[string]any
		absent []string
	}{
		{"photo url", func(c *telegram.Client) error {
			_, err := c.SendPhoto(context.Background(), "123", "https://example.com/a.jpg")
			return err
		},
			"sendPhoto", map[string]any{"chat_id": float64(123), "photo": "https://example.com/a.jpg"}, []string{"parse_mode", "disable_notification"}},
		{"photo with extras", func(c *telegram.Client) error {
			_, err := c.SendPhotoWith(context.Background(), "@channel", "AgACAgIAAxkBAAI", map[string]any{"caption": "Look", "parse_mode": "HTML"})
			return err
		}, "sendPhoto", map[string]any{"chat_id": "@channel", "photo": "AgACAgIAAxkBAAI", "caption": "Look", "parse_mode": "HTML"}, nil},
		{"extras override the base", func(c *telegram.Client) error {
			_, err := c.SendPhotoWith(context.Background(), "1", "p", map[string]any{"photo": "other", "chat_id": 2})
			return err
		}, "sendPhoto", map[string]any{"chat_id": float64(2), "photo": "other"}, nil},
		{"document", func(c *telegram.Client) error {
			_, err := c.SendDocument(context.Background(), "-100555", "https://example.com/a.pdf")
			return err
		}, "sendDocument", map[string]any{"chat_id": float64(-100555), "document": "https://example.com/a.pdf"}, nil},
		{"document with caption", func(c *telegram.Client) error {
			_, err := c.SendDocumentWith(context.Background(), "1", "d", map[string]any{"caption": "c"})
			return err
		}, "sendDocument", map[string]any{"document": "d", "caption": "c"}, nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := newFake(t)
			// Defaults must not leak into media requests.
			client := newClient(t, f, func(c *telegram.Config) {
				c.ParseMode, c.DisablePreview, c.DisableNotification = telegram.ParseModeHTML, true, true
			})
			if err := tc.call(client); err != nil {
				t.Fatal(err)
			}
			req := f.last(t)
			if req.Path != "/bot"+token+"/"+tc.path {
				t.Errorf("path = %s", req.Path)
			}
			for k, v := range tc.want {
				if req.Body[k] != v {
					t.Errorf("%s = %v, want %v", k, req.Body[k], v)
				}
			}
			for _, k := range tc.absent {
				if _, has := req.Body[k]; has {
					t.Errorf("%s must not be sent", k)
				}
			}
		})
	}

	client := newClient(t, newFake(t))
	if _, err := client.SendPhoto(context.Background(), "1", " "); !errors.Is(err, telegram.ErrMissingMedia) {
		t.Errorf("empty photo: %v", err)
	}
	if _, err := client.SendDocument(context.Background(), "", "d"); !errors.Is(err, telegram.ErrMissingChatID) {
		t.Errorf("empty chat: %v", err)
	}
}

func TestGetMe(t *testing.T) {
	f := newFake(t, reply{200, `{"ok":true,"result":{"id":123456,"is_bot":true,"first_name":"Notifier","username":"notifier_bot","can_join_groups":true}}`})
	me, err := newClient(t, f).GetMe(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if me.ID != 123456 || !me.IsBot || me.FirstName != "Notifier" || me.Username != "notifier_bot" || !strings.Contains(string(me.Raw), "can_join_groups") {
		t.Errorf("me = %+v", me)
	}
	if req := f.last(t); req.Path != "/bot"+token+"/getMe" || len(req.Body) != 0 {
		t.Errorf("request = %+v", req)
	}

	bad := newFake(t, reply{200, `{"ok":true,"result":"nope"}`})
	if _, err := newClient(t, bad).GetMe(context.Background()); err == nil {
		t.Error("a non-object getMe result must be an error")
	}
}

func TestRequestRawMethodAndResult(t *testing.T) {
	tests := []struct {
		name, body, want string
	}{
		{"result field", `{"ok":true,"result":{"message_id":42}}`, `{"message_id":42}`},
		{"scalar result", `{"ok":true,"result":true}`, `true`},
		{"no result returns the whole body", `{"ok":true}`, `{"ok":true}`},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := newFake(t, reply{200, tc.body})
			got, err := newClient(t, f).Request(context.Background(), "getChat", map[string]any{"chat_id": 42})
			if err != nil || string(got) != tc.want {
				t.Fatalf("Request = %s, %v", got, err)
			}
			if req := f.last(t); req.Path != "/bot"+token+"/getChat" || req.Body["chat_id"] != float64(42) {
				t.Errorf("request = %+v", req)
			}
		})
	}

	if _, err := newClient(t, newFake(t)).Request(context.Background(), " ", nil); !errors.Is(err, telegram.ErrMissingMethod) {
		t.Errorf("empty method: %v", err)
	}
}

func TestAPIErrors(t *testing.T) {
	tests := []struct {
		name   string
		status int
		body   string
		code   int
		desc   string
		is     error
		perm   bool
	}{
		{"bad request", 400, `{"ok":false,"error_code":400,"description":"Bad Request: chat not found"}`, 400, "Bad Request: chat not found", telegram.ErrBadRequest, true},
		{"unauthorized", 401, `{"ok":false,"error_code":401,"description":"Unauthorized"}`, 401, "Unauthorized", telegram.ErrUnauthorized, true},
		{"bot blocked", 403, `{"ok":false,"error_code":403,"description":"Forbidden: bot was blocked by the user"}`, 403, "Forbidden: bot was blocked by the user", telegram.ErrForbidden, true},
		{"not found", 404, `{"ok":false,"error_code":404,"description":"Not Found"}`, 404, "Not Found", telegram.ErrNotFound, true},
		{"server error is not retried and not permanent", 500, `{"ok":false,"error_code":500,"description":"Internal Server Error"}`, 500, "Internal Server Error", telegram.ErrServer, false},
		{"non-JSON body falls back to the HTTP status", 502, `<html>Bad Gateway</html>`, 502, "Unknown Telegram API error", telegram.ErrServer, false},
		{"ok false without code", 400, `{"ok":false,"description":"oops"}`, 400, "oops", telegram.ErrBadRequest, true},
		{"2xx but ok false", 200, `{"ok":false,"error_code":400,"description":"Bad"}`, 400, "Bad", telegram.ErrBadRequest, true},
		{"2xx non-JSON", 200, `not json`, 200, "Unknown Telegram API error", nil, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := newFake(t, reply{tc.status, tc.body})
			_, err := newClient(t, f, withRetry(3, 0)).SendText(context.Background(), "1", "x")

			var apiErr *telegram.APIError
			if !errors.As(err, &apiErr) {
				t.Fatalf("error = %v, want *APIError", err)
			}
			if apiErr.Code != tc.code || apiErr.Description != tc.desc || apiErr.HTTPStatus != tc.status || apiErr.Method != "sendMessage" {
				t.Errorf("apiErr = %+v", apiErr)
			}
			if tc.is != nil && !errors.Is(err, tc.is) {
				t.Errorf("errors.Is(%v) false", tc.is)
			}
			if apiErr.Permanent() != tc.perm {
				t.Errorf("Permanent = %v, want %v", apiErr.Permanent(), tc.perm)
			}
			if f.count() != 1 {
				t.Errorf("%d requests, only 429 is retried", f.count())
			}
		})
	}
}

func TestRateLimitExposesRetryAfterAndIsNotPermanent(t *testing.T) {
	f := newFake(t, reply{429, `{"ok":false,"error_code":429,"description":"Too Many Requests: retry after 17","parameters":{"retry_after":17}}`})
	// No retries configured: the first 429 is returned with RetryAfter filled in.
	_, err := newClient(t, f).SendText(context.Background(), "1", "x")

	var apiErr *telegram.APIError
	if !errors.As(err, &apiErr) || !apiErr.IsRateLimit() || !errors.Is(err, telegram.ErrRateLimited) {
		t.Fatalf("error = %v", err)
	}
	if apiErr.RetryAfter != 17*time.Second {
		t.Errorf("RetryAfter = %v", apiErr.RetryAfter)
	}
	if apiErr.Permanent() {
		t.Error("a rate limit must not be permanent")
	}
}

func TestMigrateToChatID(t *testing.T) {
	f := newFake(t, reply{400, `{"ok":false,"error_code":400,"description":"Bad Request: group chat was upgraded to a supergroup chat","parameters":{"migrate_to_chat_id":-100123}}`})
	_, err := newClient(t, f).SendText(context.Background(), "-1", "x")

	var apiErr *telegram.APIError
	if !errors.As(err, &apiErr) || apiErr.MigrateToChatID != -100123 {
		t.Fatalf("error = %v", err)
	}
}

func TestRateLimitIsRetriedThenSucceeds(t *testing.T) {
	f := newFake(t,
		reply{429, `{"ok":false,"error_code":429,"description":"Too Many Requests: retry after 0","parameters":{"retry_after":0}}`},
		reply{429, `{"ok":false,"error_code":429,"description":"Too Many Requests"}`}, // no retry_after: RetrySleep applies
		reply{200, okReply},
	)
	sent, err := newClient(t, f, withRetry(3, time.Millisecond)).SendText(context.Background(), "1", "x")
	if err != nil || sent.MessageID != 42 {
		t.Fatalf("sent %+v, err %v", sent, err)
	}
	if f.count() != 3 {
		t.Errorf("%d requests, want 3", f.count())
	}
}

func TestRateLimitGivesUpAfterRetryTimes(t *testing.T) {
	f := newFake(t, reply{429, `{"ok":false,"error_code":429,"description":"Too Many Requests","parameters":{"retry_after":0}}`})
	_, err := newClient(t, f, withRetry(2, 0)).SendText(context.Background(), "1", "x")

	if !errors.Is(err, telegram.ErrRateLimited) {
		t.Fatalf("error = %v", err)
	}
	if f.count() != 3 {
		t.Errorf("%d requests, want 1 + 2 retries", f.count())
	}
}

func TestRetryWaitHonorsContext(t *testing.T) {
	f := newFake(t, reply{429, `{"ok":false,"error_code":429,"description":"Too Many Requests","parameters":{"retry_after":3600}}`})
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	start := time.Now()
	_, err := newClient(t, f, withRetry(3, 0)).SendText(ctx, "1", "x")
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("error = %v, want context.DeadlineExceeded", err)
	}
	if time.Since(start) > 5*time.Second {
		t.Error("the retry wait ignored the context")
	}
}

func TestContextCancellation(t *testing.T) {
	block := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-block:
		case <-r.Context().Done():
		}
	}))
	defer srv.Close()
	defer close(block)

	client, err := telegram.New(telegram.Config{Token: token}, telegram.WithBaseURL(srv.URL))
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := client.SendText(ctx, "1", "x"); !errors.Is(err, context.Canceled) {
		t.Errorf("error = %v, want context.Canceled", err)
	}

	ctx, cancel = context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	if _, err := client.GetMe(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("error = %v, want context.DeadlineExceeded", err)
	}
}

func TestBaseURLForms(t *testing.T) {
	// Every form must reach <server>/bot<TOKEN>/<method>, like the Rust crate's fixtures.
	for name, suffix := range map[string]string{
		"root": "", "trailing slash": "/", "many trailing slashes": "///", "legacy bot suffix": "/bot",
		"legacy bot suffix slash": "/bot/", "whitespace": "  ",
	} {
		t.Run(name, func(t *testing.T) {
			f := newFake(t)
			client, err := telegram.New(telegram.Config{Token: token}, telegram.WithBaseURL(f.URL+suffix))
			if err != nil {
				t.Fatal(err)
			}
			if _, err := client.GetMe(context.Background()); err != nil {
				t.Fatal(err)
			}
			if got := f.last(t).Path; got != "/bot"+token+"/getMe" {
				t.Errorf("path = %s", got)
			}
		})
	}

	t.Run("path prefix", func(t *testing.T) {
		f := newFake(t)
		for _, base := range []string{f.URL + "/telegram", f.URL + "/telegram/bot/"} {
			client, _ := telegram.New(telegram.Config{Token: token}, telegram.WithBaseURL(base))
			if _, err := client.GetMe(context.Background()); err != nil {
				t.Fatal(err)
			}
			if got := f.last(t).Path; got != "/telegram/bot"+token+"/getMe" {
				t.Errorf("path = %s", got)
			}
		}
	})
}

func TestNewValidatesConfig(t *testing.T) {
	tests := []struct {
		name string
		cfg  telegram.Config
		opts []telegram.Option
		is   error
	}{
		{"missing token", telegram.Config{}, nil, telegram.ErrMissingToken},
		{"blank token", telegram.Config{Token: "  "}, nil, telegram.ErrMissingToken},
		{"bad parse mode", telegram.Config{Token: token, ParseMode: "xml"}, nil, telegram.ErrInvalidParseMode},
		{"negative retries", telegram.Config{Token: token, RetryTimes: -1}, nil, telegram.ErrInvalidConfig},
		{"negative timeout", telegram.Config{Token: token, Timeout: -1}, nil, telegram.ErrInvalidConfig},
		{"bad proxy", telegram.Config{Token: token, Proxy: "::nope"}, nil, telegram.ErrInvalidConfig},
		{"proxy without host", telegram.Config{Token: token, Proxy: "http://"}, nil, telegram.ErrInvalidConfig},
		{"bad base URL", telegram.Config{Token: token}, []telegram.Option{telegram.WithBaseURL("not a url")}, telegram.ErrInvalidConfig},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			client, err := telegram.New(tc.cfg, tc.opts...)
			if client != nil || !errors.Is(err, tc.is) || !errors.Is(err, telegram.ErrInvalidConfig) {
				t.Errorf("New = %v, %v; want ErrInvalidConfig wrapping %v", client, err, tc.is)
			}
		})
	}

	if _, err := telegram.New(telegram.DefaultConfig("t"), telegram.WithBaseURL("")); err != nil {
		t.Errorf("an empty base URL means the public server: %v", err)
	}
	if _, err := telegram.New(telegram.Config{Token: "t", Proxy: "http://proxy.test:3128"}); err != nil {
		t.Errorf("valid proxy: %v", err)
	}
}

func TestDefaultConfigMatchesTheRustCrate(t *testing.T) {
	c := telegram.DefaultConfig("t")
	if c.ParseMode != telegram.ParseModeHTML || c.RetryTimes != 3 || c.RetrySleep != time.Second ||
		c.Timeout != 30*time.Second || c.ConnectTimeout != 10*time.Second || c.DisablePreview || c.DisableNotification {
		t.Errorf("DefaultConfig = %v", c)
	}
}

func TestTokenIsNeverLeaked(t *testing.T) {
	cfg := telegram.Config{Token: token, Proxy: "http://user:pw@proxy.test:3128", ChatID: "@c"}
	for _, s := range []string{cfg.String(), fmt.Sprintf("%v", cfg), fmt.Sprintf("%+v", cfg), fmt.Sprintf("%#v", cfg)} {
		if strings.Contains(s, token) || strings.Contains(s, "pw@") {
			t.Errorf("secret leaked: %s", s)
		}
	}

	// Telegram echoing the token in a description.
	f := newFake(t, reply{400, `{"ok":false,"error_code":400,"description":"Bad token ` + token + ` and 123456%3AAAEhBP0av28"}`})
	_, err := newClient(t, f).SendText(context.Background(), "1", "x")
	if err == nil || strings.Contains(err.Error(), "AAEhBP0av28") || !strings.Contains(err.Error(), "[REDACTED]") {
		t.Errorf("description not redacted: %v", err)
	}

	// Transport failure: the error must not carry the URL (which holds the token).
	dead := httptest.NewServer(http.NotFoundHandler())
	url := dead.URL
	dead.Close()
	client, _ := telegram.New(telegram.Config{Token: token}, telegram.WithBaseURL(url))
	_, err = client.GetMe(context.Background())
	if err == nil || strings.Contains(err.Error(), "AAEhBP0av28") || strings.Contains(err.Error(), "/bot") {
		t.Errorf("transport error leaks the URL: %v", err)
	}
	if err != nil {
		var p permanenter
		if errors.As(err, &p) {
			t.Error("a transport failure must stay retryable")
		}
	}
}

func TestLoggerNeverSeesTextOrToken(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug}))
	f := newFake(t)
	client, _ := telegram.New(telegram.Config{Token: token}, telegram.WithBaseURL(f.URL), telegram.WithLogger(logger))

	if _, err := client.SendText(context.Background(), "@chan", "secret body text"); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	if !strings.Contains(out, "sending message") || !strings.Contains(out, "@chan") {
		t.Errorf("log = %q", out)
	}
	if strings.Contains(out, "secret body text") || strings.Contains(out, "AAEhBP0av28") {
		t.Errorf("log leaks: %q", out)
	}
}

func TestWithHTTPClient(t *testing.T) {
	f := newFake(t)
	used := false
	hc := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		used = true
		return http.DefaultTransport.RoundTrip(r)
	})}
	client, err := telegram.New(telegram.Config{Token: token}, telegram.WithBaseURL(f.URL), telegram.WithHTTPClient(hc))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.GetMe(context.Background()); err != nil || !used {
		t.Errorf("custom HTTP client not used (err %v)", err)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
