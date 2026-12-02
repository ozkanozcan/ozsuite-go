package sendgrid_test

import (
	"encoding/base64"
	"errors"
	"reflect"
	"testing"

	"github.com/ozkanozcan/ozsuite-go/sendgrid"
)

func TestPayloadBasic(t *testing.T) {
	body := payload(t, basicMail())

	if !reflect.DeepEqual(body["from"], map[string]any{"email": "billing@acme.test", "name": "Acme"}) {
		t.Errorf("from = %v", body["from"])
	}
	if body["subject"] != "Hello" {
		t.Errorf("subject = %v", body["subject"])
	}
	p := body["personalizations"].([]any)[0].(map[string]any)
	if !reflect.DeepEqual(p["to"], []any{map[string]any{"email": "taylor@example.com", "name": "Taylor"}}) {
		t.Errorf("to = %v", p["to"])
	}
	if _, ok := p["cc"]; ok {
		t.Error("empty cc must be left out")
	}
	if !reflect.DeepEqual(body["content"], []any{map[string]any{"type": "text/plain", "value": "Hi"}}) {
		t.Errorf("content = %v", body["content"])
	}
}

func TestPayloadTextBeforeHTML(t *testing.T) {
	m := basicMail()
	m.HTML = "<p>Hi</p>"
	content := payload(t, m)["content"].([]any)

	if len(content) != 2 || content[0].(map[string]any)["type"] != "text/plain" || content[1].(map[string]any)["type"] != "text/html" {
		t.Errorf("content = %v", content)
	}
}

func TestPayloadHTMLOnly(t *testing.T) {
	m := basicMail()
	m.Text, m.HTML = "", "<p>Hi</p>"
	content := payload(t, m)["content"].([]any)

	if len(content) != 1 || content[0].(map[string]any)["type"] != "text/html" {
		t.Errorf("content = %v", content)
	}
}

func TestPayloadDeduplicatesRecipients(t *testing.T) {
	m := basicMail()
	m.To = []sendgrid.Address{{Email: "a@x.test"}, {Email: "A@X.test"}}
	m.CC = []sendgrid.Address{{Email: "a@x.test"}, {Email: "c@x.test"}}
	m.BCC = []sendgrid.Address{{Email: "c@x.test"}, {Email: "b@x.test"}}
	p := payload(t, m)["personalizations"].([]any)[0].(map[string]any)

	emails := func(field string) []string {
		var out []string
		list, _ := p[field].([]any)
		for _, item := range list {
			out = append(out, item.(map[string]any)["email"].(string))
		}

		return out
	}
	if got := emails("to"); !reflect.DeepEqual(got, []string{"a@x.test"}) {
		t.Errorf("to = %v", got)
	}
	if got := emails("cc"); !reflect.DeepEqual(got, []string{"c@x.test"}) {
		t.Errorf("cc = %v", got)
	}
	if got := emails("bcc"); !reflect.DeepEqual(got, []string{"b@x.test"}) {
		t.Errorf("bcc = %v", got)
	}
}

func TestPayloadReplyTo(t *testing.T) {
	m := basicMail()
	m.ReplyTo = []sendgrid.Address{{Email: "r1@x.test"}}
	body := payload(t, m)
	if !reflect.DeepEqual(body["reply_to"], map[string]any{"email": "r1@x.test"}) {
		t.Errorf("reply_to = %v", body["reply_to"])
	}
	if _, ok := body["reply_to_list"]; ok {
		t.Error("a single reply-to must not use reply_to_list")
	}

	m.ReplyTo = append(m.ReplyTo, sendgrid.Address{Email: "r2@x.test", Name: "R2"})
	body = payload(t, m)
	if _, ok := body["reply_to"]; ok {
		t.Error("several reply-to must not use reply_to")
	}
	if list := body["reply_to_list"].([]any); len(list) != 2 {
		t.Errorf("reply_to_list = %v", list)
	}
}

func TestPayloadAttachments(t *testing.T) {
	m := basicMail()
	m.Attachments = []sendgrid.Attachment{
		{Content: []byte("PDF"), Filename: "a.pdf", Type: "application/pdf"},
		{Content: []byte("PNG"), Filename: "logo.png", Type: "image/png", ContentID: "logo"},
	}
	list := payload(t, m)["attachments"].([]any)

	first, second := list[0].(map[string]any), list[1].(map[string]any)
	if first["content"] != base64.StdEncoding.EncodeToString([]byte("PDF")) || first["disposition"] != "attachment" ||
		first["filename"] != "a.pdf" || first["type"] != "application/pdf" {
		t.Errorf("first = %v", first)
	}
	if _, ok := first["content_id"]; ok {
		t.Error("an ordinary attachment has no content_id")
	}
	if second["disposition"] != "inline" || second["content_id"] != "logo" {
		t.Errorf("second = %v", second)
	}
}

func TestPayloadHeadersTagsAndCustomArgs(t *testing.T) {
	m := basicMail()
	m.Headers = map[string]string{"X-Campaign": "fall"}
	m.Tags = map[string]string{"campaign": "launch", "user_id": "1"}
	m.Options.CustomArgs = map[string]string{"user_id": "7"}
	body := payload(t, m)

	if !reflect.DeepEqual(body["headers"], map[string]any{"X-Campaign": "fall"}) {
		t.Errorf("headers = %v", body["headers"])
	}
	if !reflect.DeepEqual(body["custom_args"], map[string]any{"campaign": "launch", "user_id": "7"}) {
		t.Errorf("custom_args = %v", body["custom_args"])
	}
}

func TestPayloadOptions(t *testing.T) {
	m := basicMail()
	m.Text = ""
	m.Options = sendgrid.Options{
		TemplateID:          "d-123",
		DynamicTemplateData: map[string]any{"first_name": "Taylor"},
		Categories:          []string{"welcome", "onboarding"},
		SendAt:              1_900_000_000,
		BatchID:             "batch-1",
		ASM:                 &sendgrid.ASM{GroupID: 1234, GroupsToDisplay: []int64{1234, 55}},
		IPPoolName:          "transactional",
		MailSettings:        map[string]any{"bypass_list_management": map[string]any{"enable": true}},
		TrackingSettings:    map[string]any{"click_tracking": map[string]any{"enable": false}},
		Sandbox:             true,
		Extra:               map[string]any{"subject": "Overridden"},
	}
	body := payload(t, m)

	if _, ok := body["content"]; ok {
		t.Error("a template mail needs no content")
	}
	p := body["personalizations"].([]any)[0].(map[string]any)
	if !reflect.DeepEqual(p["dynamic_template_data"], map[string]any{"first_name": "Taylor"}) {
		t.Errorf("dynamic_template_data = %v", p["dynamic_template_data"])
	}
	want := map[string]any{
		"template_id":  "d-123",
		"categories":   []any{"welcome", "onboarding"},
		"send_at":      float64(1_900_000_000),
		"batch_id":     "batch-1",
		"asm":          map[string]any{"group_id": float64(1234), "groups_to_display": []any{float64(1234), float64(55)}},
		"ip_pool_name": "transactional",
		"mail_settings": map[string]any{
			"bypass_list_management": map[string]any{"enable": true},
			"sandbox_mode":           map[string]any{"enable": true},
		},
		"tracking_settings": map[string]any{"click_tracking": map[string]any{"enable": false}},
		"subject":           "Overridden",
	}
	for key, value := range want {
		if !reflect.DeepEqual(body[key], value) {
			t.Errorf("%s = %v, want %v", key, body[key], value)
		}
	}
}

func TestSandboxDoesNotMutateOptions(t *testing.T) {
	m := basicMail()
	m.Options.MailSettings = map[string]any{"footer": true}
	m.Options.Sandbox = true
	payload(t, m)

	if _, ok := m.Options.MailSettings["sandbox_mode"]; ok {
		t.Error("Payload must not change the caller's MailSettings")
	}
}

func TestValidate(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*sendgrid.Mail)
		want   error
	}{
		{"ok", func(*sendgrid.Mail) {}, nil},
		{"no from", func(m *sendgrid.Mail) { m.From = sendgrid.Address{} }, sendgrid.ErrMissingFrom},
		{"no to", func(m *sendgrid.Mail) { m.To = nil }, sendgrid.ErrMissingRecipient},
		{"cc only", func(m *sendgrid.Mail) { m.To = nil; m.CC = []sendgrid.Address{{Email: "c@x.test"}} }, sendgrid.ErrMissingRecipient},
		{"no content", func(m *sendgrid.Mail) { m.Text = "" }, sendgrid.ErrMissingContent},
		{"template needs no body", func(m *sendgrid.Mail) { m.Text = ""; m.Options.TemplateID = "d-1" }, nil},
		{"empty attachment", func(m *sendgrid.Mail) {
			m.Attachments = []sendgrid.Attachment{{Filename: "a.txt"}}
		}, sendgrid.ErrInvalidAttachment},
		{"nameless attachment", func(m *sendgrid.Mail) {
			m.Attachments = []sendgrid.Attachment{{Content: []byte("x")}}
		}, sendgrid.ErrInvalidAttachment},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := basicMail()
			tt.mutate(&m)
			err := m.Validate()
			if !errors.Is(err, tt.want) && !(err == nil && tt.want == nil) {
				t.Fatalf("Validate() = %v, want %v", err, tt.want)
			}
			if _, perr := m.Payload(); (perr == nil) != (tt.want == nil) {
				t.Errorf("Payload() error = %v", perr)
			}
			if err != nil {
				var p interface{ Permanent() bool }
				if !errors.As(err, &p) || !p.Permanent() {
					t.Error("local errors must be permanent")
				}
			}
		})
	}
}
