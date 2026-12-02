package telegram_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/ozkanozcan/ozsuite-go/telegram"
)

const secret = "s3cret_Token-1"

const (
	messageJSON  = `{"update_id":10000,"message":{"message_id":1365,"from":{"id":1111111,"is_bot":false,"first_name":"Ada","last_name":"L","username":"ada","language_code":"tr"},"chat":{"id":1111111,"first_name":"Ada","username":"ada","type":"private"},"date":1441645532,"text":"/start hello","entities":[{"type":"bot_command","offset":0,"length":6}],"unknown_field":{"x":1}}}`
	editedJSON   = `{"update_id":10001,"edited_message":{"message_id":1365,"from":{"id":1111111,"is_bot":false,"first_name":"Ada"},"chat":{"id":1111111,"type":"private"},"date":1441645532,"text":"edited"}}`
	channelJSON  = `{"update_id":10002,"channel_post":{"message_id":5,"chat":{"id":-1001234567,"title":"News","type":"channel"},"date":1441645600,"text":"post"}}`
	editedChan   = `{"update_id":10003,"edited_channel_post":{"message_id":5,"chat":{"id":-1001234567,"title":"News","type":"channel"},"date":1441645600,"text":"post v2"}}`
	callbackJSON = `{"update_id":10004,"callback_query":{"id":"4382bfdwdsb323b2d9","from":{"id":1111111,"is_bot":false,"first_name":"Ada"},"message":{"message_id":77,"chat":{"id":-100777,"title":"Ops","type":"supergroup"},"date":1441645000,"text":"Deploy?"},"chat_instance":"x","data":"ack:7"}}`
	memberJSON   = `{"update_id":10005,"my_chat_member":{"chat":{"id":-100888,"title":"Team","type":"group"},"from":{"id":1111111,"is_bot":false,"first_name":"Ada"},"date":1441646000,"old_chat_member":{"user":{"id":42,"is_bot":true,"first_name":"Bot"},"status":"member"},"new_chat_member":{"user":{"id":42,"is_bot":true,"first_name":"Bot"},"status":"kicked","until_date":0}}}`
	mediaJSON    = `{"update_id":10006,"message":{"message_id":9,"chat":{"id":5,"type":"private"},"date":1,"caption":"look","photo":[{"file_id":"small","file_unique_id":"u1","width":90,"height":60,"file_size":1200},{"file_id":"big","file_unique_id":"u2","width":800,"height":533}],"document":{"file_id":"doc1","file_unique_id":"u3","file_name":"r.pdf","mime_type":"application/pdf","file_size":99},"reply_to_message":{"message_id":8,"chat":{"id":5,"type":"private"},"date":0,"text":"orig"}}}`
	unknownJSON  = `{"update_id":10007,"poll":{"id":"1"}}`
)

func TestParseUpdateKinds(t *testing.T) {
	tests := []struct {
		name     string
		body     string
		kind     telegram.UpdateKind
		chatID   int64
		hasChat  bool
		wantText string
	}{
		{"message", messageJSON, telegram.UpdateMessage, 1111111, true, "/start hello"},
		{"edited message", editedJSON, telegram.UpdateEditedMessage, 1111111, true, "edited"},
		{"channel post", channelJSON, telegram.UpdateChannelPost, -1001234567, true, "post"},
		{"edited channel post", editedChan, telegram.UpdateEditedChannelPost, -1001234567, true, "post v2"},
		{"callback query", callbackJSON, telegram.UpdateCallbackQuery, -100777, true, ""},
		{"my chat member", memberJSON, telegram.UpdateMyChatMember, -100888, true, ""},
		{"media", mediaJSON, telegram.UpdateMessage, 5, true, ""},
		{"unknown kind", unknownJSON, telegram.UpdateUnknown, 0, false, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			u, err := telegram.ParseUpdate(strings.NewReader(tt.body))
			if err != nil {
				t.Fatal(err)
			}
			if u.Kind() != tt.kind {
				t.Errorf("Kind = %q, want %q", u.Kind(), tt.kind)
			}
			id, ok := u.ChatID()
			if id != tt.chatID || ok != tt.hasChat {
				t.Errorf("ChatID = %d, %v", id, ok)
			}
			if tt.wantText != "" {
				m := u.Message
				for _, p := range []*telegram.IncomingMessage{u.EditedMessage, u.ChannelPost, u.EditedChannelPost} {
					if p != nil {
						m = p
					}
				}
				if m.Text != tt.wantText {
					t.Errorf("Text = %q, want %q", m.Text, tt.wantText)
				}
			}
		})
	}
}

func TestParseUpdateFields(t *testing.T) {
	u, err := telegram.ParseUpdate(strings.NewReader(messageJSON))
	if err != nil {
		t.Fatal(err)
	}
	want := telegram.Update{UpdateID: 10000, Message: &telegram.IncomingMessage{
		MessageID: 1365, Date: 1441645532, Text: "/start hello",
		From:     &telegram.User{ID: 1111111, FirstName: "Ada", LastName: "L", Username: "ada", LanguageCode: "tr"},
		Chat:     &telegram.Chat{ID: 1111111, Type: "private", FirstName: "Ada", Username: "ada"},
		Entities: []telegram.MessageEntity{{Type: "bot_command", Offset: 0, Length: 6}},
	}}
	if !reflect.DeepEqual(u, want) {
		t.Errorf("update = %+v\nwant     %+v", u.Message, want.Message)
	}

	u, _ = telegram.ParseUpdate(strings.NewReader(mediaJSON))
	m := u.Message
	if m.Caption != "look" || len(m.Photo) != 2 || m.Photo[1].FileID != "big" || m.Photo[0].FileSize != 1200 ||
		m.Document == nil || m.Document.FileID != "doc1" || m.Document.MimeType != "application/pdf" ||
		m.ReplyToMessage == nil || m.ReplyToMessage.MessageID != 8 || m.ReplyToMessage.Text != "orig" {
		t.Errorf("media message = %+v", m)
	}

	u, _ = telegram.ParseUpdate(strings.NewReader(callbackJSON))
	cq := u.CallbackQuery
	if cq.ID != "4382bfdwdsb323b2d9" || cq.Data != "ack:7" || cq.From.ID != 1111111 || cq.Message.MessageID != 77 {
		t.Errorf("callback = %+v", cq)
	}

	u, _ = telegram.ParseUpdate(strings.NewReader(memberJSON))
	cm := u.MyChatMember
	if cm.Chat.Title != "Team" || cm.OldChatMember.Status != "member" || cm.NewChatMember.Status != "kicked" || cm.NewChatMember.User.ID != 42 {
		t.Errorf("my_chat_member = %+v", cm)
	}
}

func TestParseUpdateErrors(t *testing.T) {
	tests := []struct {
		name string
		body string
		want error
	}{
		{"malformed", `{"update_id":`, telegram.ErrInvalidUpdate},
		{"not an object", `[1,2]`, telegram.ErrInvalidUpdate},
		{"empty", ``, telegram.ErrInvalidUpdate},
		{"no update id", `{"message":{"message_id":1}}`, telegram.ErrInvalidUpdate},
		{"too large", `{"update_id":1,"pad":"` + strings.Repeat("x", int(telegram.DefaultMaxBodyBytes)) + `"}`, telegram.ErrBodyTooLarge},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := telegram.ParseUpdate(strings.NewReader(tt.body))
			if !errors.Is(err, tt.want) {
				t.Fatalf("error = %v, want %v", err, tt.want)
			}
			var p interface{ Permanent() bool }
			if !errors.As(err, &p) || !p.Permanent() {
				t.Errorf("error %v is not permanent", err)
			}
		})
	}
}

func post(body string, header map[string]string) *http.Request {
	r := httptest.NewRequest(http.MethodPost, "/telegram/webhook", strings.NewReader(body))
	for k, v := range header {
		r.Header.Set(k, v)
	}

	return r
}

func TestVerifySecretToken(t *testing.T) {
	tests := []struct {
		name   string
		header map[string]string
		secret string
		want   error
	}{
		{"right", map[string]string{telegram.SecretTokenHeader: secret}, secret, nil},
		{"missing header", nil, secret, telegram.ErrInvalidSecretToken},
		{"wrong", map[string]string{telegram.SecretTokenHeader: "nope"}, secret, telegram.ErrInvalidSecretToken},
		{"prefix of the secret", map[string]string{telegram.SecretTokenHeader: secret[:4]}, secret, telegram.ErrInvalidSecretToken},
		{"empty secret, empty header", nil, "", telegram.ErrMissingSecret},
		{"empty secret, some header", map[string]string{telegram.SecretTokenHeader: "x"}, "", telegram.ErrMissingSecret},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := telegram.VerifySecretToken(post("", tt.header), tt.secret)
			if !errors.Is(err, tt.want) && !(err == nil && tt.want == nil) {
				t.Errorf("error = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestWebhookHandler(t *testing.T) {
	good := map[string]string{telegram.SecretTokenHeader: secret}
	boom := errors.New("boom")

	tests := []struct {
		name       string
		method     string
		secret     string
		header     map[string]string
		body       string
		fnErr      error
		opts       []telegram.WebhookOption
		wantStatus int
		wantCalled bool
	}{
		{"ok", http.MethodPost, secret, good, messageJSON, nil, nil, 200, true},
		{"missing header", http.MethodPost, secret, nil, messageJSON, nil, nil, 401, false},
		{"wrong header", http.MethodPost, secret, map[string]string{telegram.SecretTokenHeader: "x"}, messageJSON, nil, nil, 401, false},
		{"empty configured secret", http.MethodPost, "", nil, messageJSON, nil, nil, 500, false},
		{"get", http.MethodGet, secret, good, "", nil, nil, 405, false},
		{"put", http.MethodPut, secret, good, messageJSON, nil, nil, 405, false},
		{"malformed json", http.MethodPost, secret, good, `{"update_id":`, nil, nil, 400, false},
		{"no update id", http.MethodPost, secret, good, `{}`, nil, nil, 400, false},
		{"oversize", http.MethodPost, secret, good, messageJSON, nil, []telegram.WebhookOption{telegram.WithMaxBodyBytes(50)}, 413, false},
		{"exactly at the limit", http.MethodPost, secret, good, unknownJSON, nil, []telegram.WebhookOption{telegram.WithMaxBodyBytes(int64(len(unknownJSON)))}, 200, true},
		{"fn error retries", http.MethodPost, secret, good, messageJSON, boom, nil, 500, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got []telegram.Update
			h := telegram.NewWebhookHandler(tt.secret, func(ctx context.Context, u telegram.Update) error {
				got = append(got, u)
				return tt.fnErr
			}, tt.opts...)

			r := httptest.NewRequest(tt.method, "/hook", strings.NewReader(tt.body))
			for k, v := range tt.header {
				r.Header.Set(k, v)
			}
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)

			if w.Code != tt.wantStatus {
				t.Errorf("status = %d, want %d (%s)", w.Code, tt.wantStatus, w.Body)
			}
			if (len(got) == 1) != tt.wantCalled || len(got) > 1 {
				t.Errorf("fn calls = %d, want called=%v", len(got), tt.wantCalled)
			}
			if tt.wantCalled && tt.fnErr == nil && got[0].UpdateID == 0 {
				t.Errorf("fn got %+v", got[0])
			}
			if tt.wantStatus == 405 && w.Header().Get("Allow") != "POST" {
				t.Errorf("Allow = %q", w.Header().Get("Allow"))
			}
		})
	}
}

func TestWebhookHandlerPassesTheRequestContext(t *testing.T) {
	type key struct{}
	var seen any
	h := telegram.NewWebhookHandler(secret, func(ctx context.Context, _ telegram.Update) error {
		seen = ctx.Value(key{})
		return nil
	})
	r := post(messageJSON, map[string]string{telegram.SecretTokenHeader: secret})
	r = r.WithContext(context.WithValue(r.Context(), key{}, "yes"))
	h.ServeHTTP(httptest.NewRecorder(), r)

	if seen != "yes" {
		t.Errorf("context value = %v", seen)
	}
}

func TestSetWebhook(t *testing.T) {
	f := newFake(t, reply{200, `{"ok":true,"result":true,"description":"Webhook was set"}`})
	client := newClient(t, f)

	err := client.SetWebhook(context.Background(), telegram.WebhookConfig{
		URL: "https://example.com/hook", SecretToken: secret, AllowedUpdates: []string{"message", "callback_query"},
		MaxConnections: 10, DropPendingUpdates: true, IPAddress: "203.0.113.5",
	})
	if err != nil {
		t.Fatal(err)
	}

	req := f.last(t)
	if req.Method != http.MethodPost || req.Path != "/bot"+token+"/setWebhook" {
		t.Errorf("request = %s %s", req.Method, req.Path)
	}
	want := map[string]any{
		"url": "https://example.com/hook", "secret_token": secret, "allowed_updates": []any{"message", "callback_query"},
		"max_connections": float64(10), "drop_pending_updates": true, "ip_address": "203.0.113.5",
	}
	if !reflect.DeepEqual(req.Body, want) {
		t.Errorf("body = %v", req.Body)
	}
}

func TestSetWebhookMinimalBody(t *testing.T) {
	f := newFake(t, reply{200, `{"ok":true,"result":true}`})
	if err := newClient(t, f).SetWebhook(context.Background(), telegram.WebhookConfig{URL: "https://example.com/hook"}); err != nil {
		t.Fatal(err)
	}
	if want := map[string]any{"url": "https://example.com/hook"}; !reflect.DeepEqual(f.last(t).Body, want) {
		t.Errorf("body = %v", f.last(t).Body)
	}
}

func TestSetWebhookErrors(t *testing.T) {
	f := newFake(t, reply{400, `{"ok":false,"error_code":400,"description":"Bad Request: bad webhook: HTTPS url must be provided for webhook"}`})
	client := newClient(t, f)

	tests := []struct {
		name string
		cfg  telegram.WebhookConfig
		want error
		hits int
	}{
		{"no url", telegram.WebhookConfig{}, telegram.ErrMissingWebhookURL, 0},
		{"blank url", telegram.WebhookConfig{URL: "  "}, telegram.ErrMissingWebhookURL, 0},
		{"bad secret chars", telegram.WebhookConfig{URL: "https://x", SecretToken: "has space"}, telegram.ErrInvalidSecret, 0},
		{"secret too long", telegram.WebhookConfig{URL: "https://x", SecretToken: strings.Repeat("a", 257)}, telegram.ErrInvalidSecret, 0},
		{"telegram refuses", telegram.WebhookConfig{URL: "http://x"}, telegram.ErrBadRequest, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			before := f.count()
			err := client.SetWebhook(context.Background(), tt.cfg)
			if !errors.Is(err, tt.want) {
				t.Errorf("error = %v, want %v", err, tt.want)
			}
			if got := f.count() - before; got != tt.hits {
				t.Errorf("requests = %d, want %d", got, tt.hits)
			}
		})
	}
}

func TestDeleteWebhook(t *testing.T) {
	for _, drop := range []bool{false, true} {
		f := newFake(t, reply{200, `{"ok":true,"result":true}`})
		if err := newClient(t, f).DeleteWebhook(context.Background(), drop); err != nil {
			t.Fatal(err)
		}
		req := f.last(t)
		if req.Path != "/bot"+token+"/deleteWebhook" || req.Body["drop_pending_updates"] != drop {
			t.Errorf("drop=%v request = %s %v", drop, req.Path, req.Body)
		}
	}

	f := newFake(t, reply{401, `{"ok":false,"error_code":401,"description":"Unauthorized"}`})
	if err := newClient(t, f).DeleteWebhook(context.Background(), false); !errors.Is(err, telegram.ErrUnauthorized) {
		t.Errorf("error = %v", err)
	}
}

func TestGetWebhookInfo(t *testing.T) {
	f := newFake(t, reply{200, `{"ok":true,"result":{"url":"https://example.com/hook","has_custom_certificate":false,"pending_update_count":3,"ip_address":"203.0.113.5","last_error_date":1700000000,"last_error_message":"Connection timed out","max_connections":40,"allowed_updates":["message"],"future_field":1}}`})
	info, err := newClient(t, f).GetWebhookInfo(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	want := telegram.WebhookInfo{
		URL: "https://example.com/hook", PendingUpdateCount: 3, IPAddress: "203.0.113.5",
		LastErrorDate: 1700000000, LastErrorMessage: "Connection timed out", MaxConnections: 40, AllowedUpdates: []string{"message"},
	}
	if !reflect.DeepEqual(info, want) {
		t.Errorf("info = %+v", info)
	}
	if req := f.last(t); req.Path != "/bot"+token+"/getWebhookInfo" {
		t.Errorf("path = %s", req.Path)
	}
}

func TestGetWebhookInfoErrors(t *testing.T) {
	f := newFake(t, reply{200, `{"ok":true,"result":"not an object"}`})
	var apiErr *telegram.APIError
	if _, err := newClient(t, f).GetWebhookInfo(context.Background()); !errors.As(err, &apiErr) || apiErr.Method != "getWebhookInfo" {
		t.Errorf("error = %v", err)
	}

	f = newFake(t, reply{500, `{"ok":false,"error_code":500,"description":"Internal"}`})
	if _, err := newClient(t, f).GetWebhookInfo(context.Background()); !errors.Is(err, telegram.ErrServer) {
		t.Errorf("error = %v", err)
	}
}

func TestAnswerCallbackQuery(t *testing.T) {
	f := newFake(t, reply{200, `{"ok":true,"result":true}`})
	client := newClient(t, f)

	err := client.AnswerCallbackQuery(context.Background(), telegram.CallbackAnswer{
		CallbackQueryID: "4382bfdwdsb323b2d9", Text: "Done", ShowAlert: true, URL: "https://example.com", CacheTime: 5,
	})
	if err != nil {
		t.Fatal(err)
	}
	req := f.last(t)
	want := map[string]any{"callback_query_id": "4382bfdwdsb323b2d9", "text": "Done", "show_alert": true, "url": "https://example.com", "cache_time": float64(5)}
	if req.Path != "/bot"+token+"/answerCallbackQuery" || !reflect.DeepEqual(req.Body, want) {
		t.Errorf("request = %s %v", req.Path, req.Body)
	}

	if err := client.AnswerCallbackQuery(context.Background(), telegram.CallbackAnswer{CallbackQueryID: "q"}); err != nil {
		t.Fatal(err)
	}
	if want := map[string]any{"callback_query_id": "q"}; !reflect.DeepEqual(f.last(t).Body, want) {
		t.Errorf("minimal body = %v", f.last(t).Body)
	}

	before := f.count()
	if err := client.AnswerCallbackQuery(context.Background(), telegram.CallbackAnswer{}); !errors.Is(err, telegram.ErrMissingCallbackID) || f.count() != before {
		t.Errorf("error = %v", err)
	}
}

func TestAnswerCallbackQueryAPIError(t *testing.T) {
	f := newFake(t, reply{400, `{"ok":false,"error_code":400,"description":"Bad Request: query is too old and response timeout expired or query ID is invalid"}`})
	err := newClient(t, f).AnswerCallbackQuery(context.Background(), telegram.CallbackAnswer{CallbackQueryID: "old"})
	var apiErr *telegram.APIError
	if !errors.As(err, &apiErr) || !apiErr.Permanent() {
		t.Errorf("error = %v", err)
	}
}

func TestWebhookCallsHonorContext(t *testing.T) {
	f := newFake(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := newClient(t, f).SetWebhook(ctx, telegram.WebhookConfig{URL: "https://example.com/hook"}); !errors.Is(err, context.Canceled) {
		t.Errorf("error = %v", err)
	}
}
