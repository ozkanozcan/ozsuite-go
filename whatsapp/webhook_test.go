package whatsapp_test

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/ozkanozcan/ozsuite-go/whatsapp"
)

const (
	verifyToken = "my-verify-token"
	appSecret   = "my-app-secret"
)

func sign(body, secret string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(body))

	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

// envelope wraps a change value in the notification shape Meta posts.
func envelope(value string) string {
	return `{"object":"whatsapp_business_account","entry":[{"id":"102290129340398","changes":[{"field":"messages","value":` + value + `}]}]}`
}

const metadata = `"messaging_product":"whatsapp","metadata":{"display_phone_number":"15550783881","phone_number_id":"106540352242922"}`

func messageValue(contactName, message string) string {
	return `{` + metadata + `,"contacts":[{"profile":{"name":"` + contactName + `"},"wa_id":"16315551181"}],"messages":[` + message + `]}`
}

func statusValue(status string) string {
	return `{` + metadata + `,"statuses":[` + status + `]}`
}

var (
	textMessage = envelope(messageValue("Sheena Nelson",
		`{"from":"16315551181","id":"wamid.ABGGFlA5FpafAgo6tHcNmNjXmuSf","timestamp":"1504902988","text":{"body":"this is a text message"},"type":"text"}`))
	imageMessage = envelope(messageValue("Sheena Nelson",
		`{"from":"16315551181","id":"wamid.img1","timestamp":"1504902988","type":"image","image":{"caption":"Look at this","mime_type":"image/jpeg","sha256":"Rje7f0b7","id":"1003383421387256"}}`))
	documentMessage = envelope(messageValue("Sheena Nelson",
		`{"from":"16315551181","id":"wamid.doc1","timestamp":"1504902988","type":"document","document":{"caption":"Invoice","filename":"invoice.pdf","mime_type":"application/pdf","sha256":"abc","id":"doc-media-1"}}`))
	audioMessage = envelope(messageValue("Sheena Nelson",
		`{"from":"16315551181","id":"wamid.aud1","timestamp":"1504902988","type":"audio","audio":{"mime_type":"audio/ogg; codecs=opus","sha256":"abc","id":"aud-media-1","voice":true}}`))
	videoMessage = envelope(messageValue("Sheena Nelson",
		`{"from":"16315551181","id":"wamid.vid1","timestamp":"1504902988","type":"video","video":{"caption":"Clip","mime_type":"video/mp4","sha256":"abc","id":"vid-media-1"}}`))
	stickerMessage = envelope(messageValue("Sheena Nelson",
		`{"from":"16315551181","id":"wamid.stk1","timestamp":"1504902988","type":"sticker","sticker":{"mime_type":"image/webp","sha256":"abc","id":"stk-media-1","animated":false}}`))
	locationMessage = envelope(messageValue("Sheena Nelson",
		`{"from":"16315551181","id":"wamid.loc1","timestamp":"1504902988","type":"location","location":{"latitude":41.0082,"longitude":28.9784,"name":"Istanbul","address":"Fatih"}}`))
	buttonMessage = envelope(messageValue("Sheena Nelson",
		`{"context":{"from":"15550783881","id":"wamid.orig"},"from":"16315551181","id":"wamid.btn1","timestamp":"1504902988","type":"button","button":{"payload":"Yes-Button-Payload","text":"Yes"}}`))
	buttonReplyMessage = envelope(messageValue("Sheena Nelson",
		`{"context":{"from":"15550783881","id":"wamid.orig"},"from":"16315551181","id":"wamid.int1","timestamp":"1504902988","type":"interactive","interactive":{"type":"button_reply","button_reply":{"id":"btn-1","title":"Approve"}}}`))
	listReplyMessage = envelope(messageValue("Sheena Nelson",
		`{"context":{"from":"15550783881","id":"wamid.orig"},"from":"16315551181","id":"wamid.int2","timestamp":"1504902988","type":"interactive","interactive":{"type":"list_reply","list_reply":{"id":"row-2","title":"Express","description":"1-2 days"}}}`))
	reactionMessage = envelope(messageValue("Sheena Nelson",
		`{"from":"16315551181","id":"wamid.rea1","timestamp":"1504902988","type":"reaction","reaction":{"message_id":"wamid.orig","emoji":"👍"}}`))
	unsupportedMessage = envelope(messageValue("Sheena Nelson",
		`{"from":"16315551181","id":"wamid.uns1","timestamp":"1504902988","type":"unsupported","errors":[{"code":131051,"title":"Message type is not currently supported","message":"Message type is not currently supported","error_data":{"details":"Unsupported message type"}}]}`))

	statusSent = envelope(statusValue(
		`{"id":"wamid.sent1","status":"sent","timestamp":"1504902988","recipient_id":"16315551181","conversation":{"id":"conv-1","expiration_timestamp":"1504989388","origin":{"type":"service"}},"pricing":{"billable":true,"pricing_model":"CBP","category":"service"}}`))
	statusDelivered = envelope(statusValue(
		`{"id":"wamid.del1","status":"delivered","timestamp":"1504902990","recipient_id":"16315551181","conversation":{"id":"conv-1","origin":{"type":"service"}},"pricing":{"billable":false,"pricing_model":"CBP","category":"service","type":"free_customer_service"}}`))
	statusRead = envelope(statusValue(
		`{"id":"wamid.read1","status":"read","timestamp":"1504902995","recipient_id":"16315551181"}`))
	statusFailed = envelope(statusValue(
		`{"id":"wamid.fail1","status":"failed","timestamp":"1504902998","recipient_id":"16315551181","errors":[{"code":131047,"title":"Re-engagement message","message":"Re-engagement message","error_data":{"details":"Message failed to send because more than 24 hours have passed since the customer last replied to this number."},"href":"https://developers.facebook.com/docs/whatsapp/cloud-api/support/error-codes/"}]}`))
)

func TestVerifyChallenge(t *testing.T) {
	good := func() url.Values {
		return url.Values{"hub.mode": {"subscribe"}, "hub.verify_token": {verifyToken}, "hub.challenge": {"1158201444"}}
	}
	tests := []struct {
		name   string
		query  func() url.Values
		token  string
		want   string
		wantIs error
	}{
		{"valid", good, verifyToken, "1158201444", nil},
		{"wrong token", func() url.Values { q := good(); q.Set("hub.verify_token", "nope"); return q }, verifyToken, "", whatsapp.ErrInvalidVerifyToken},
		{"token missing from query", func() url.Values { q := good(); q.Del("hub.verify_token"); return q }, verifyToken, "", whatsapp.ErrInvalidVerifyToken},
		{"token with different length", func() url.Values { q := good(); q.Set("hub.verify_token", verifyToken+"x"); return q }, verifyToken, "", whatsapp.ErrInvalidVerifyToken},
		{"empty configured token", func() url.Values { q := good(); q.Set("hub.verify_token", ""); return q }, "", "", whatsapp.ErrMissingVerifyToken},
		{"wrong mode", func() url.Values { q := good(); q.Set("hub.mode", "unsubscribe"); return q }, verifyToken, "", whatsapp.ErrInvalidVerifyRequest},
		{"no mode", func() url.Values { q := good(); q.Del("hub.mode"); return q }, verifyToken, "", whatsapp.ErrInvalidVerifyRequest},
		{"no challenge", func() url.Values { q := good(); q.Del("hub.challenge"); return q }, verifyToken, "", whatsapp.ErrInvalidVerifyRequest},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := whatsapp.VerifyChallenge(tc.query(), tc.token)
			if tc.wantIs == nil {
				if err != nil || got != tc.want {
					t.Fatalf("got %q, %v", got, err)
				}

				return
			}
			if !errors.Is(err, tc.wantIs) || got != "" {
				t.Fatalf("got %q, %v, want %v", got, err, tc.wantIs)
			}
		})
	}
}

func TestVerifySignature(t *testing.T) {
	body := []byte(textMessage)
	valid := sign(textMessage, appSecret)
	tests := []struct {
		name   string
		body   []byte
		header string
		secret string
		wantIs error
	}{
		{"valid", body, valid, appSecret, nil},
		{"valid with surrounding space", body, " " + valid + " ", appSecret, nil},
		{"wrong secret", body, valid, "other-secret", whatsapp.ErrInvalidSignature},
		{"tampered body", append([]byte(nil), body[:len(body)-1]...), valid, appSecret, whatsapp.ErrInvalidSignature},
		{"missing header", body, "", appSecret, whatsapp.ErrInvalidSignature},
		{"wrong prefix", body, "sha1=" + strings.TrimPrefix(valid, "sha256="), appSecret, whatsapp.ErrInvalidSignature},
		{"no prefix", body, strings.TrimPrefix(valid, "sha256="), appSecret, whatsapp.ErrInvalidSignature},
		{"not hex", body, "sha256=zzzz", appSecret, whatsapp.ErrInvalidSignature},
		{"truncated digest", body, valid[:len(valid)-2], appSecret, whatsapp.ErrInvalidSignature},
		{"empty app secret", body, sign(textMessage, ""), "", whatsapp.ErrMissingAppSecret},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := whatsapp.VerifySignature(tc.body, tc.header, tc.secret)
			if tc.wantIs == nil {
				if err != nil {
					t.Fatalf("err = %v", err)
				}

				return
			}
			if !errors.Is(err, tc.wantIs) {
				t.Fatalf("err = %v, want %v", err, tc.wantIs)
			}
		})
	}
}

func TestWebhookErrorsArePermanent(t *testing.T) {
	for _, err := range []error{
		whatsapp.ErrInvalidSignature, whatsapp.ErrMissingAppSecret, whatsapp.ErrInvalidVerifyToken,
		whatsapp.ErrMissingVerifyToken, whatsapp.ErrInvalidWebhook,
	} {
		p, ok := err.(interface{ Permanent() bool })
		if !ok || !p.Permanent() {
			t.Errorf("%v is not permanent", err)
		}
	}
}

func TestParseWebhookMessages(t *testing.T) {
	tests := []struct {
		name  string
		body  string
		check func(t *testing.T, m whatsapp.InboundMessage)
	}{
		{"text", textMessage, func(t *testing.T, m whatsapp.InboundMessage) {
			if m.Type != "text" || m.Text == nil || m.Text.Body != "this is a text message" || m.Content() != "this is a text message" {
				t.Errorf("text = %+v", m)
			}
			if m.ID != "wamid.ABGGFlA5FpafAgo6tHcNmNjXmuSf" || m.From != "16315551181" {
				t.Errorf("ids = %+v", m)
			}
			if !m.Time().Equal(time.Unix(1504902988, 0)) {
				t.Errorf("time = %v", m.Time())
			}
		}},
		{"image", imageMessage, func(t *testing.T, m whatsapp.InboundMessage) {
			if m.Image == nil || m.Image.ID != "1003383421387256" || m.Image.MimeType != "image/jpeg" || m.Image.Caption != "Look at this" || m.Media() != m.Image || m.Content() != "Look at this" {
				t.Errorf("image = %+v", m.Image)
			}
		}},
		{"document", documentMessage, func(t *testing.T, m whatsapp.InboundMessage) {
			if m.Document == nil || m.Document.Filename != "invoice.pdf" || m.Document.MimeType != "application/pdf" || m.Document.ID != "doc-media-1" {
				t.Errorf("document = %+v", m.Document)
			}
		}},
		{"audio", audioMessage, func(t *testing.T, m whatsapp.InboundMessage) {
			if m.Audio == nil || !m.Audio.Voice || m.Audio.ID != "aud-media-1" || m.Media() != m.Audio || m.Content() != "" {
				t.Errorf("audio = %+v", m.Audio)
			}
		}},
		{"video", videoMessage, func(t *testing.T, m whatsapp.InboundMessage) {
			if m.Video == nil || m.Video.Caption != "Clip" || m.Video.MimeType != "video/mp4" {
				t.Errorf("video = %+v", m.Video)
			}
		}},
		{"sticker", stickerMessage, func(t *testing.T, m whatsapp.InboundMessage) {
			if m.Sticker == nil || m.Sticker.MimeType != "image/webp" || m.Media() != m.Sticker {
				t.Errorf("sticker = %+v", m.Sticker)
			}
		}},
		{"location", locationMessage, func(t *testing.T, m whatsapp.InboundMessage) {
			if m.Location == nil || m.Location.Latitude != 41.0082 || m.Location.Longitude != 28.9784 || m.Location.Name != "Istanbul" || m.Location.Address != "Fatih" {
				t.Errorf("location = %+v", m.Location)
			}
		}},
		{"button", buttonMessage, func(t *testing.T, m whatsapp.InboundMessage) {
			if m.Button == nil || m.Button.Payload != "Yes-Button-Payload" || m.Button.Text != "Yes" || m.Content() != "Yes" {
				t.Errorf("button = %+v", m.Button)
			}
			if m.Context == nil || m.Context.ID != "wamid.orig" || m.Context.From != "15550783881" {
				t.Errorf("context = %+v", m.Context)
			}
		}},
		{"interactive button reply", buttonReplyMessage, func(t *testing.T, m whatsapp.InboundMessage) {
			i := m.Interactive
			if i == nil || i.Type != "button_reply" || i.ButtonReply == nil || i.ButtonReply.ID != "btn-1" || i.ButtonReply.Title != "Approve" || m.Content() != "Approve" {
				t.Errorf("interactive = %+v", i)
			}
		}},
		{"interactive list reply", listReplyMessage, func(t *testing.T, m whatsapp.InboundMessage) {
			i := m.Interactive
			if i == nil || i.Type != "list_reply" || i.ListReply == nil || i.ListReply.ID != "row-2" || i.ListReply.Description != "1-2 days" || m.Content() != "Express" {
				t.Errorf("interactive = %+v", i)
			}
		}},
		{"reaction", reactionMessage, func(t *testing.T, m whatsapp.InboundMessage) {
			if m.Reaction == nil || m.Reaction.MessageID != "wamid.orig" || m.Reaction.Emoji != "\U0001F44D" {
				t.Errorf("reaction = %+v", m.Reaction)
			}
		}},
		{"unsupported", unsupportedMessage, func(t *testing.T, m whatsapp.InboundMessage) {
			if len(m.Errors) != 1 || m.Errors[0].Code != 131051 {
				t.Errorf("errors = %+v", m.Errors)
			}
		}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			hook, err := whatsapp.ParseWebhook([]byte(tc.body))
			if err != nil {
				t.Fatalf("ParseWebhook: %v", err)
			}
			if hook.Object != "whatsapp_business_account" || len(hook.Entry) != 1 || hook.Entry[0].ID != "102290129340398" ||
				hook.Entry[0].Changes[0].Field != "messages" || hook.Entry[0].Changes[0].Value.MessagingProduct != "whatsapp" {
				t.Fatalf("envelope = %+v", hook)
			}
			msgs := hook.Messages()
			if len(msgs) != 1 {
				t.Fatalf("messages = %d", len(msgs))
			}
			m := msgs[0]
			if m.PhoneNumberID != "106540352242922" || m.DisplayPhoneNumber != "15550783881" || m.ContactName != "Sheena Nelson" {
				t.Errorf("context = %q %q %q", m.PhoneNumberID, m.DisplayPhoneNumber, m.ContactName)
			}
			if len(hook.Statuses()) != 0 {
				t.Error("unexpected statuses")
			}
			tc.check(t, m)
		})
	}
}

func TestParseWebhookStatuses(t *testing.T) {
	tests := []struct {
		name   string
		body   string
		status string
		errMsg bool
	}{
		{"sent", statusSent, whatsapp.StatusSent, false},
		{"delivered", statusDelivered, whatsapp.StatusDelivered, false},
		{"read", statusRead, whatsapp.StatusRead, false},
		{"failed", statusFailed, whatsapp.StatusFailed, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			hook, err := whatsapp.ParseWebhook([]byte(tc.body))
			if err != nil {
				t.Fatal(err)
			}
			statuses := hook.Statuses()
			if len(statuses) != 1 || len(hook.Messages()) != 0 {
				t.Fatalf("statuses = %d", len(statuses))
			}
			s := statuses[0]
			if s.Status != tc.status || s.RecipientID != "16315551181" || s.PhoneNumberID != "106540352242922" || s.DisplayPhoneNumber != "15550783881" {
				t.Errorf("status = %+v", s)
			}
			if s.Time().IsZero() {
				t.Error("Time is zero")
			}
			if (s.Err() != nil) != tc.errMsg {
				t.Errorf("Err() = %v", s.Err())
			}
		})
	}

	t.Run("pricing and conversation", func(t *testing.T) {
		hook, _ := whatsapp.ParseWebhook([]byte(statusSent))
		s := hook.Statuses()[0]
		if s.Conversation == nil || s.Conversation.ID != "conv-1" || s.Conversation.Origin.Type != "service" || s.Conversation.ExpirationTimestamp != "1504989388" {
			t.Errorf("conversation = %+v", s.Conversation)
		}
		if s.Pricing == nil || !s.Pricing.Billable || s.Pricing.PricingModel != "CBP" || s.Pricing.Category != "service" {
			t.Errorf("pricing = %+v", s.Pricing)
		}
	})

	t.Run("failed status exposes an APIError", func(t *testing.T) {
		hook, _ := whatsapp.ParseWebhook([]byte(statusFailed))
		s := hook.Statuses()[0]
		apiErr := s.Err()
		if apiErr == nil || apiErr.Code != 131047 || !apiErr.IsOutsideMessageWindow() || !apiErr.Permanent() {
			t.Fatalf("Err() = %+v", apiErr)
		}
		if !errors.Is(apiErr, whatsapp.ErrOutsideWindow) {
			t.Error("does not match ErrOutsideWindow")
		}
		if text, ok := apiErr.Describe(); !ok || text.EN == "" {
			t.Error("Describe has no text")
		}
		if !strings.Contains(apiErr.Description, "Re-engagement") {
			t.Errorf("Description = %q", apiErr.Description)
		}
		if s.Errors[0].ErrorData.Details == "" || s.Errors[0].Href == "" {
			t.Errorf("error = %+v", s.Errors[0])
		}
	})
}

func TestWebhookErrorDescriptionFallbacks(t *testing.T) {
	tests := []struct {
		name string
		e    whatsapp.WebhookError
		want string
	}{
		{"message", whatsapp.WebhookError{Code: 1, Title: "t", Message: "m"}, "m"},
		{"details", whatsapp.WebhookError{Code: 1, Title: "t"}, "d"},
		{"title", whatsapp.WebhookError{Code: 1, Title: "t"}, "t"},
	}
	tests[1].e.ErrorData.Details = "d"
	for _, tc := range tests {
		if got := tc.e.APIError().Description; got != tc.want {
			t.Errorf("%s: %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestParseWebhookMixedAndInvalid(t *testing.T) {
	t.Run("several messages and statuses keep order and contacts", func(t *testing.T) {
		body := `{"object":"whatsapp_business_account","entry":[
			{"id":"1","changes":[{"field":"messages","value":{"metadata":{"phone_number_id":"P1","display_phone_number":"111"},
				"contacts":[{"wa_id":"a","profile":{"name":"Ann"}},{"wa_id":"b","profile":{"name":"Bob"}}],
				"messages":[{"id":"m1","from":"b","type":"text","text":{"body":"1"}},{"id":"m2","from":"a","type":"text","text":{"body":"2"}}],
				"statuses":[{"id":"s1","status":"read"}]}}]},
			{"id":"2","changes":[{"field":"messages","value":{"metadata":{"phone_number_id":"P2"},"messages":[{"id":"m3","from":"zzz","type":"text","text":{"body":"3"}}]}}]}]}`
		hook, err := whatsapp.ParseWebhook([]byte(body))
		if err != nil {
			t.Fatal(err)
		}
		msgs := hook.Messages()
		got := fmt.Sprintf("%s:%s:%s,%s:%s:%s,%s:%s:%q", msgs[0].ID, msgs[0].PhoneNumberID, msgs[0].ContactName,
			msgs[1].ID, msgs[1].PhoneNumberID, msgs[1].ContactName, msgs[2].ID, msgs[2].PhoneNumberID, msgs[2].ContactName)
		if got != `m1:P1:Bob,m2:P1:Ann,m3:P2:""` || len(hook.Statuses()) != 1 {
			t.Errorf("got %s, statuses %d", got, len(hook.Statuses()))
		}
	})

	t.Run("unknown fields and types are tolerated", func(t *testing.T) {
		hook, err := whatsapp.ParseWebhook([]byte(`{"object":"x","brand_new":1,"entry":[{"id":"1","changes":[{"field":"flows","value":{"foo":{"bar":1}}}]}]}`))
		if err != nil || len(hook.Messages()) != 0 || len(hook.Statuses()) != 0 {
			t.Errorf("%+v, %v", hook, err)
		}
	})

	for _, body := range []string{"", "not json", `{"entry":"x"}`, `[1]`} {
		if _, err := whatsapp.ParseWebhook([]byte(body)); !errors.Is(err, whatsapp.ErrInvalidWebhook) {
			t.Errorf("ParseWebhook(%q) err = %v", body, err)
		}
	}

	if !(whatsapp.WebhookMessage{Timestamp: "x"}).Time().IsZero() {
		t.Error("bad timestamp should give the zero time")
	}
}

func post(t *testing.T, h http.Handler, body, header string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/webhook", strings.NewReader(body))
	if header != "" {
		req.Header.Set(whatsapp.SignatureHeader, header)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	return rec
}

func TestWebhookHandlerGet(t *testing.T) {
	cfg := whatsapp.WebhookConfig{VerifyToken: verifyToken, AppSecret: appSecret}
	tests := []struct {
		name   string
		cfg    whatsapp.WebhookConfig
		query  string
		status int
		body   string
	}{
		{"valid", cfg, "hub.mode=subscribe&hub.verify_token=" + verifyToken + "&hub.challenge=1158201444", 200, "1158201444"},
		{"bad token", cfg, "hub.mode=subscribe&hub.verify_token=bad&hub.challenge=1", 403, ""},
		{"malformed", cfg, "hub.verify_token=" + verifyToken, 400, ""},
		{"no token configured", whatsapp.WebhookConfig{AppSecret: appSecret}, "hub.mode=subscribe&hub.verify_token=&hub.challenge=1", 500, ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			h := whatsapp.NewWebhookHandler(tc.cfg, nil)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/webhook?"+tc.query, nil))
			if rec.Code != tc.status {
				t.Fatalf("status = %d, want %d", rec.Code, tc.status)
			}
			if tc.status == 200 {
				if rec.Body.String() != tc.body || !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/plain") {
					t.Errorf("body = %q, type = %q", rec.Body.String(), rec.Header().Get("Content-Type"))
				}
			} else if strings.Contains(rec.Body.String(), verifyToken) {
				t.Error("response leaks the token")
			}
		})
	}
}

func TestWebhookHandlerPost(t *testing.T) {
	cfg := whatsapp.WebhookConfig{VerifyToken: verifyToken, AppSecret: appSecret}
	fnErr := errors.New("database down")
	tests := []struct {
		name       string
		cfg        whatsapp.WebhookConfig
		body       string
		header     string
		fn         func(context.Context, whatsapp.Webhook) error
		opts       []whatsapp.WebhookOption
		status     int
		wantCalled bool
	}{
		{"valid text", cfg, textMessage, sign(textMessage, appSecret), nil, nil, 200, true},
		{"valid status", cfg, statusFailed, sign(statusFailed, appSecret), nil, nil, 200, true},
		{"bad signature", cfg, textMessage, sign(textMessage, "wrong"), nil, nil, 401, false},
		{"missing signature", cfg, textMessage, "", nil, nil, 401, false},
		{"wrong prefix", cfg, textMessage, "sha1=" + strings.TrimPrefix(sign(textMessage, appSecret), "sha256="), nil, nil, 401, false},
		{"body changed after signing", cfg, textMessage + " ", sign(textMessage, appSecret), nil, nil, 401, false},
		{"no app secret configured", whatsapp.WebhookConfig{VerifyToken: verifyToken}, textMessage, sign(textMessage, ""), nil, nil, 500, false},
		{"signed but not json", cfg, "not json", sign("not json", appSecret), nil, nil, 400, false},
		{"callback error", cfg, textMessage, sign(textMessage, appSecret), func(context.Context, whatsapp.Webhook) error { return fnErr }, nil, 500, true},
		{"oversize body", cfg, textMessage, sign(textMessage, appSecret), nil, []whatsapp.WebhookOption{whatsapp.WithMaxBodyBytes(16)}, 413, false},
		{"exactly at the limit", cfg, textMessage, sign(textMessage, appSecret), nil, []whatsapp.WebhookOption{whatsapp.WithMaxBodyBytes(int64(len(textMessage)))}, 200, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			called := false
			var got whatsapp.Webhook
			fn := tc.fn
			h := whatsapp.NewWebhookHandler(tc.cfg, func(ctx context.Context, w whatsapp.Webhook) error {
				called, got = true, w
				if fn != nil {
					return fn(ctx, w)
				}

				return nil
			}, tc.opts...)

			rec := post(t, h, tc.body, tc.header)
			if rec.Code != tc.status {
				t.Fatalf("status = %d, want %d (%s)", rec.Code, tc.status, rec.Body.String())
			}
			if called != tc.wantCalled {
				t.Errorf("callback called = %v, want %v", called, tc.wantCalled)
			}
			if called && got.Object != "whatsapp_business_account" {
				t.Errorf("callback got %+v", got)
			}
		})
	}

	t.Run("nil callback only acknowledges", func(t *testing.T) {
		if rec := post(t, whatsapp.NewWebhookHandler(cfg, nil), textMessage, sign(textMessage, appSecret)); rec.Code != 200 {
			t.Errorf("status = %d", rec.Code)
		}
	})

	t.Run("callback sees the request context", func(t *testing.T) {
		type key struct{}
		h := whatsapp.NewWebhookHandler(cfg, func(ctx context.Context, _ whatsapp.Webhook) error {
			if ctx.Value(key{}) != "v" {
				return errors.New("context value missing")
			}

			return nil
		})
		req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(textMessage)).WithContext(context.WithValue(context.Background(), key{}, "v"))
		req.Header.Set(whatsapp.SignatureHeader, sign(textMessage, appSecret))
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != 200 {
			t.Errorf("status = %d", rec.Code)
		}
	})
}

func TestWebhookHandlerOtherMethods(t *testing.T) {
	h := whatsapp.NewWebhookHandler(whatsapp.WebhookConfig{VerifyToken: verifyToken, AppSecret: appSecret}, nil)
	for _, method := range []string{http.MethodPut, http.MethodDelete, http.MethodPatch, http.MethodHead} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(method, "/webhook", nil))
		if rec.Code != http.StatusMethodNotAllowed || rec.Header().Get("Allow") != "GET, POST" {
			t.Errorf("%s: status %d, Allow %q", method, rec.Code, rec.Header().Get("Allow"))
		}
	}
}

func TestWebhookConfigRedactsSecrets(t *testing.T) {
	cfg := whatsapp.WebhookConfig{VerifyToken: verifyToken, AppSecret: appSecret}
	for _, text := range []string{fmt.Sprint(cfg), fmt.Sprintf("%v %+v %#v %s", cfg, cfg, cfg, cfg), cfg.String()} {
		if strings.Contains(text, verifyToken) || strings.Contains(text, appSecret) {
			t.Errorf("secret leaked: %s", text)
		}
	}
	if !strings.Contains(whatsapp.WebhookConfig{}.String(), "<unset>") {
		t.Error("unset secrets should show <unset>")
	}
}

func TestMarkAsRead(t *testing.T) {
	t.Run("request shape", func(t *testing.T) {
		f := newFake(t, reply{200, `{"success":true}`})
		client := newClient(t, f)

		if err := client.MarkAsRead(context.Background(), " wamid.HBgM123 "); err != nil {
			t.Fatalf("MarkAsRead: %v", err)
		}
		req := f.last(t)
		if req.Method != http.MethodPost || req.Path != "/v27.0/"+testPhoneID+"/messages" {
			t.Errorf("request = %s %s", req.Method, req.Path)
		}
		if req.Header.Get("Authorization") != "Bearer "+testToken || req.Header.Get("Content-Type") != "application/json" {
			t.Errorf("headers = %v", req.Header)
		}
		want := map[string]any{"messaging_product": "whatsapp", "status": "read", "message_id": "wamid.HBgM123"}
		if len(req.Body) != len(want) {
			t.Fatalf("body = %v", req.Body)
		}
		for k, v := range want {
			if req.Body[k] != v {
				t.Errorf("body[%s] = %v, want %v", k, req.Body[k], v)
			}
		}
	})

	t.Run("blank id makes no request", func(t *testing.T) {
		f := newFake(t)
		if err := newClient(t, f).MarkAsRead(context.Background(), "  "); !errors.Is(err, whatsapp.ErrMissingMessageID) || f.count() != 0 {
			t.Errorf("err = %v, requests = %d", err, f.count())
		}
	})

	t.Run("Meta refusal is an APIError", func(t *testing.T) {
		f := newFake(t, metaError(401, 190, "Invalid OAuth access token"))
		err := newClient(t, f).MarkAsRead(context.Background(), "wamid.1")
		var apiErr *whatsapp.APIError
		if !errors.As(err, &apiErr) || !errors.Is(err, whatsapp.ErrAuth) {
			t.Errorf("err = %v", err)
		}
	})

	t.Run("cancelled context", func(t *testing.T) {
		f := newFake(t)
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		if err := newClient(t, f).MarkAsRead(ctx, "wamid.1"); !errors.Is(err, context.Canceled) {
			t.Errorf("err = %v", err)
		}
	})
}
