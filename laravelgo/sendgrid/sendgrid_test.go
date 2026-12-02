package sendgrid_test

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
	"go.laravel.com/laraveltest"
	"go.laravel.com/mail"

	"github.com/ozkanozcan/ozsuite-go/laravelgo/sendgrid"
)

const testKey = "SG.test-key"

type request struct {
	Method string
	Path   string
	Auth   string
	Body   map[string]any
}

type fakeSendGrid struct {
	*httptest.Server
	mu       sync.Mutex
	requests []request
}

func newFake(t *testing.T, status int, response string) *fakeSendGrid {
	t.Helper()

	f := &fakeSendGrid{}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var body map[string]any
		_ = json.Unmarshal(raw, &body)

		f.mu.Lock()
		f.requests = append(f.requests, request{Method: r.Method, Path: r.URL.Path, Auth: r.Header.Get("Authorization"), Body: body})
		f.mu.Unlock()

		w.Header().Set("X-Message-Id", "msg-1")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, response)
	}))
	t.Cleanup(f.Close)

	return f
}

func (f *fakeSendGrid) all() []request {
	f.mu.Lock()
	defer f.mu.Unlock()

	return append([]request(nil), f.requests...)
}

// env is the test environment; an empty value in extra removes the variable.
func env(f *fakeSendGrid, extra map[string]string) map[string]string {
	vars := map[string]string{
		"MAIL_MAILER":       "sendgrid",
		"MAIL_FROM_ADDRESS": "billing@acme.test",
		"MAIL_FROM_NAME":    "Acme",
		"SENDGRID_API_KEY":  testKey,
		"SENDGRID_ENDPOINT": f.URL,
	}
	for k, v := range extra {
		if v == "" {
			delete(vars, k)

			continue
		}
		vars[k] = v
	}

	return vars
}

func app(t *testing.T, vars map[string]string, configure ...func(*sendgrid.Config)) *laraveltest.Client {
	t.Helper()

	return laraveltest.New(t, laravel.Options{Packages: []laravel.Package{sendgrid.New(configure...)}}, laraveltest.Env(vars))
}

func taylor() mail.Address { return mail.Address{Name: "Taylor", Email: "taylor@example.com"} }

type permanenter interface{ Permanent() bool }

func TestSendsAnEmailThroughTheSendGridMailer(t *testing.T) {
	f := newFake(t, http.StatusAccepted, "")
	client := app(t, env(f, nil))

	err := mail.To(taylor()).Send(client.Context(), mail.Message{
		Subject: "Welcome",
		HTML:    "<p>Thanks for signing up.</p>",
		Text:    "Thanks for signing up.",
		CC:      []mail.Address{{Email: "cc@example.com"}},
		BCC:     []mail.Address{{Email: "bcc@example.com"}},
		ReplyTo: []mail.Address{{Email: "support@acme.test", Name: "Support"}},
		Headers: map[string]string{"X-Campaign": "launch"},
		Tags:    map[string]string{"user_id": "7"},
	})
	if err != nil {
		t.Fatal(err)
	}

	reqs := f.all()
	if len(reqs) != 1 {
		t.Fatalf("requests = %d", len(reqs))
	}
	r := reqs[0]
	if r.Method != http.MethodPost || r.Path != "/v3/mail/send" || r.Auth != "Bearer "+testKey {
		t.Errorf("request = %+v", r)
	}
	if from := r.Body["from"].(map[string]any); from["email"] != "billing@acme.test" || from["name"] != "Acme" {
		t.Errorf("from = %v", from)
	}
	if r.Body["subject"] != "Welcome" {
		t.Errorf("subject = %v", r.Body["subject"])
	}
	p := r.Body["personalizations"].([]any)[0].(map[string]any)
	for field, want := range map[string]string{"to": "taylor@example.com", "cc": "cc@example.com", "bcc": "bcc@example.com"} {
		list := p[field].([]any)
		if len(list) != 1 || list[0].(map[string]any)["email"] != want {
			t.Errorf("%s = %v", field, list)
		}
	}
	if p["to"].([]any)[0].(map[string]any)["name"] != "Taylor" {
		t.Error("the recipient name is lost")
	}
	content := r.Body["content"].([]any)
	if len(content) != 2 || content[0].(map[string]any)["type"] != "text/plain" || content[1].(map[string]any)["type"] != "text/html" {
		t.Errorf("content = %v", content)
	}
	if reply := r.Body["reply_to"].(map[string]any); reply["email"] != "support@acme.test" {
		t.Errorf("reply_to = %v", reply)
	}
	if headers := r.Body["headers"].(map[string]any); headers["X-Campaign"] != "launch" {
		t.Errorf("headers = %v", headers)
	}
	if args := r.Body["custom_args"].(map[string]any); args["user_id"] != "7" {
		t.Errorf("custom_args = %v", args)
	}
}

func TestPlainTextOnlyEmail(t *testing.T) {
	f := newFake(t, http.StatusAccepted, "")
	client := app(t, env(f, nil))

	if err := mail.To(taylor()).Send(client.Context(), mail.Message{Subject: "Plain", Text: "Hello"}); err != nil {
		t.Fatal(err)
	}
	content := f.all()[0].Body["content"].([]any)
	if len(content) != 1 || content[0].(map[string]any)["type"] != "text/plain" {
		t.Errorf("content = %v", content)
	}
}

func TestSendGridOptions(t *testing.T) {
	f := newFake(t, http.StatusOK, "")
	client := app(t, env(f, nil))

	err := mail.To(taylor()).Send(client.Context(), mail.Message{
		Subject: "Welcome",
		Options: []mail.TransportOption{sendgrid.Options{
			TemplateID:          "d-123",
			DynamicTemplateData: map[string]any{"first_name": "Taylor"},
			Categories:          []string{"welcome"},
			CustomArgs:          map[string]string{"user_id": "7"},
			Sandbox:             true,
			ASM:                 &sendgrid.ASM{GroupID: 12},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}

	body := f.all()[0].Body
	if body["template_id"] != "d-123" {
		t.Errorf("template_id = %v", body["template_id"])
	}
	p := body["personalizations"].([]any)[0].(map[string]any)
	if p["dynamic_template_data"].(map[string]any)["first_name"] != "Taylor" {
		t.Errorf("dynamic_template_data = %v", p["dynamic_template_data"])
	}
	if cats := body["categories"].([]any); len(cats) != 1 || cats[0] != "welcome" {
		t.Errorf("categories = %v", cats)
	}
	if body["custom_args"].(map[string]any)["user_id"] != "7" {
		t.Errorf("custom_args = %v", body["custom_args"])
	}
	if sandbox := body["mail_settings"].(map[string]any)["sandbox_mode"].(map[string]any); sandbox["enable"] != true {
		t.Errorf("sandbox_mode = %v", sandbox)
	}
	if body["asm"].(map[string]any)["group_id"] != float64(12) {
		t.Errorf("asm = %v", body["asm"])
	}
}

func TestAttachmentsAndInlineImages(t *testing.T) {
	f := newFake(t, http.StatusAccepted, "")
	client := app(t, env(f, nil))

	err := mail.To(taylor()).Send(client.Context(), mail.Message{
		Subject:     "Invoice",
		HTML:        `<img src="cid:logo">`,
		Attachments: []mail.Attachment{mail.AttachData([]byte("PDF-DATA"), "invoice.pdf")},
		Inline:      map[string]mail.Attachment{"logo": mail.AttachData([]byte("PNG-DATA"), "logo.png")},
	})
	if err != nil {
		t.Fatal(err)
	}

	list := f.all()[0].Body["attachments"].([]any)
	if len(list) != 2 {
		t.Fatalf("attachments = %v", list)
	}
	var plain, inline map[string]any
	for _, item := range list {
		a := item.(map[string]any)
		if a["disposition"] == "inline" {
			inline = a
		} else {
			plain = a
		}
	}
	if plain == nil || plain["filename"] != "invoice.pdf" || plain["content"] != "UERGLURBVEE=" {
		t.Errorf("attachment = %v", plain)
	}
	if inline == nil || inline["content_id"] != "logo" || inline["filename"] != "logo.png" {
		t.Errorf("inline = %v", inline)
	}
}

func TestQueuedEmailKeepsItsOptions(t *testing.T) {
	f := newFake(t, http.StatusAccepted, "")
	client := app(t, env(f, nil))
	ctx := client.Context()

	email, err := mail.Render(ctx, mail.Message{
		Subject: "Queued",
		Text:    "Hi",
		To:      []mail.Address{taylor()},
		Options: []mail.TransportOption{sendgrid.Options{TemplateID: "d-9", Categories: []string{"queued"}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(email)
	if err != nil {
		t.Fatal(err)
	}
	var decoded mail.Email
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatal(err)
	}

	if err := laravel.ServicesOf[*sendgrid.Package](ctx).Transport().Send(ctx, &decoded); err != nil {
		t.Fatal(err)
	}

	body := f.all()[0].Body
	if body["template_id"] != "d-9" || body["categories"].([]any)[0] != "queued" {
		t.Errorf("body = %v", body)
	}
}

func TestRejectionIsATypedError(t *testing.T) {
	tests := []struct {
		status    int
		body      string
		permanent bool
	}{
		{http.StatusBadRequest, `{"errors":[{"message":"bad from","field":"from"}]}`, true},
		{http.StatusUnauthorized, `{"errors":[{"message":"invalid key"}]}`, true},
		{http.StatusTooManyRequests, `{"errors":[{"message":"slow down"}]}`, false},
		{http.StatusInternalServerError, `oops`, false},
	}
	for _, tt := range tests {
		t.Run(http.StatusText(tt.status), func(t *testing.T) {
			f := newFake(t, tt.status, tt.body)
			client := app(t, env(f, nil))

			err := mail.To(taylor()).Send(client.Context(), mail.Message{Subject: "x", Text: "y"})

			var rejected *mail.RejectedError
			if !errors.As(err, &rejected) || rejected.Status != tt.status || rejected.Provider != "SendGrid" {
				t.Fatalf("err = %T %v", err, err)
			}
			var api *sendgrid.APIError
			if !errors.As(err, &api) || api.Status != tt.status {
				t.Fatalf("no *APIError in %v", err)
			}
			var p permanenter
			if !errors.As(err, &p) || p.Permanent() != tt.permanent {
				t.Errorf("Permanent = %v, want %v", p != nil && p.Permanent(), tt.permanent)
			}
			if strings.Contains(err.Error(), testKey) {
				t.Error("the API key leaked into the error")
			}
		})
	}
}

func TestCategorySentinelsSeeThroughTheWrapper(t *testing.T) {
	f := newFake(t, http.StatusForbidden, `{"errors":[{"message":"no"}]}`)
	err := mail.To(taylor()).Send(app(t, env(f, nil)).Context(), mail.Message{Subject: "x", Text: "y"})

	if !errors.Is(err, sendgrid.ErrAuth) || errors.Is(err, sendgrid.ErrRateLimited) {
		t.Errorf("err = %v", err)
	}
}

func TestEmailWithoutBodyOrTemplateIsRefusedLocally(t *testing.T) {
	f := newFake(t, http.StatusAccepted, "")
	client := app(t, env(f, nil))
	ctx := client.Context()

	email, err := mail.Render(ctx, mail.Message{Subject: "Empty", Text: "x", To: []mail.Address{taylor()}})
	if err != nil {
		t.Fatal(err)
	}
	email.Text, email.HTML = "", ""

	err = laravel.ServicesOf[*sendgrid.Package](ctx).Transport().Send(ctx, email)
	var p permanenter
	if !errors.Is(err, sendgrid.ErrMissingContent) || !errors.As(err, &p) || !p.Permanent() {
		t.Fatalf("err = %v", err)
	}
	if len(f.all()) != 0 {
		t.Error("SendGrid must not be called")
	}
}

func TestContextCancellation(t *testing.T) {
	f := newFake(t, http.StatusAccepted, "")
	client := app(t, env(f, nil))
	ctx, cancel := context.WithCancel(client.Context())
	cancel()

	err := mail.To(taylor()).Send(ctx, mail.Message{Subject: "x", Text: "y"})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v", err)
	}
	if len(f.all()) != 0 {
		t.Error("SendGrid must not be called")
	}
}

func TestRegisterReadsTheEnvironment(t *testing.T) {
	f := newFake(t, http.StatusAccepted, "")
	client := app(t, env(f, map[string]string{"SENDGRID_TIMEOUT": "5"}))

	c := sendgrid.From(client.Context())
	if c == nil {
		t.Fatal("no client")
	}
	if c.Config().APIKey != testKey || c.Config().Timeout.Seconds() != 5 || c.BaseURL() != f.URL {
		t.Errorf("config = %v, base = %s", c.Config(), c.BaseURL())
	}
	if strings.Contains(c.Config().String(), "test-key") {
		t.Error("Config.String leaks the key")
	}
}

func TestRegisterDefaultsToTheGlobalEndpoint(t *testing.T) {
	client := laraveltest.New(t, laravel.Options{Packages: []laravel.Package{sendgrid.New()}},
		laraveltest.Env(map[string]string{"SENDGRID_API_KEY": testKey}))

	c := sendgrid.From(client.Context())
	if c.BaseURL() != sendgrid.DefaultBaseURL || c.Config().Timeout.Seconds() != 30 {
		t.Errorf("base = %s, timeout = %s", c.BaseURL(), c.Config().Timeout)
	}
}

func TestConfigureFunctionsOverrideTheEnvironment(t *testing.T) {
	f := newFake(t, http.StatusAccepted, "")
	other := newFake(t, http.StatusAccepted, "")
	client := app(t, env(f, nil), func(cfg *sendgrid.Config) { cfg.BaseURL = other.URL; cfg.APIKey = "SG.other" })

	if err := mail.To(taylor()).Send(client.Context(), mail.Message{Subject: "x", Text: "y"}); err != nil {
		t.Fatal(err)
	}
	if len(f.all()) != 0 || len(other.all()) != 1 || other.all()[0].Auth != "Bearer SG.other" {
		t.Errorf("env fake = %d, other fake = %+v", len(f.all()), other.all())
	}
}

func TestMissingKeyWhenSendGridIsTheDefaultMailerStopsStartup(t *testing.T) {
	f := newFake(t, http.StatusAccepted, "")
	err := startErr(t, env(f, map[string]string{"SENDGRID_API_KEY": ""}))

	if !errors.Is(err, sendgrid.ErrMissingAPIKey) || !strings.Contains(err.Error(), "SENDGRID_API_KEY") {
		t.Fatalf("err = %v", err)
	}
}

func TestMissingKeyOtherwiseFailsEachSendOnly(t *testing.T) {
	f := newFake(t, http.StatusAccepted, "")
	client := app(t, env(f, map[string]string{"SENDGRID_API_KEY": "", "MAIL_MAILER": "log"}))

	if sendgrid.From(client.Context()) != nil {
		t.Error("there must be no client without a key")
	}
	err := mail.Use("sendgrid").To(taylor()).Send(client.Context(), mail.Message{Subject: "x", Text: "y"})
	var p permanenter
	if !errors.Is(err, sendgrid.ErrMissingAPIKey) || !errors.As(err, &p) || !p.Permanent() {
		t.Fatalf("err = %v", err)
	}
	if len(f.all()) != 0 {
		t.Error("SendGrid must not be called")
	}
}

func TestInvalidSettingsStopStartup(t *testing.T) {
	f := newFake(t, http.StatusAccepted, "")
	err := startErr(t, env(f, map[string]string{"SENDGRID_ENDPOINT": "not a url"}))

	if !errors.Is(err, sendgrid.ErrInvalidConfig) {
		t.Fatalf("err = %v", err)
	}
}

func TestPerEmailMailerSelection(t *testing.T) {
	f := newFake(t, http.StatusAccepted, "")
	client := app(t, env(f, map[string]string{"MAIL_MAILER": "log"}))

	if err := mail.Use("sendgrid").To(taylor()).Send(client.Context(), mail.Message{Subject: "x", Text: "y"}); err != nil {
		t.Fatal(err)
	}
	if len(f.all()) != 1 {
		t.Errorf("requests = %d", len(f.all()))
	}
}

func TestRegisterIsIdempotent(t *testing.T) {
	f := newFake(t, http.StatusAccepted, "")
	pkg := sendgrid.New()
	if pkg.Client() != nil || pkg.Transport() != nil {
		t.Fatal("an unregistered package has no client or transport")
	}

	client := laraveltest.New(t, laravel.Options{Packages: []laravel.Package{pkg}}, laraveltest.Env(env(f, nil)))
	if err := mail.To(taylor()).Send(client.Context(), mail.Message{Subject: "x", Text: "y"}); err != nil {
		t.Fatal(err)
	}
	if pkg.Client() == nil || pkg.Transport() == nil {
		t.Error("the package must expose its client and transport")
	}
}

func TestNewTransportRegistersUnderAnotherName(t *testing.T) {
	f := newFake(t, http.StatusAccepted, "")
	coreClient, err := newCoreClient(f.URL)
	if err != nil {
		t.Fatal(err)
	}
	transport := sendgrid.NewTransport(coreClient)

	client := laraveltest.New(t, laravel.Options{
		Register: func(app *laravel.Registrar) error {
			app.Mailer("marketing", transport)

			return nil
		},
	}, laraveltest.Env(map[string]string{"MAIL_MAILER": "marketing", "MAIL_FROM_ADDRESS": "m@acme.test"}))

	if err := mail.To(taylor()).Send(client.Context(), mail.Message{Subject: "x", Text: "y"}); err != nil {
		t.Fatal(err)
	}
	if len(f.all()) != 1 {
		t.Errorf("requests = %d", len(f.all()))
	}
}
