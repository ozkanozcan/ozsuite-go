package whatsapp_test

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/ozkanozcan/ozsuite-go/whatsapp"
)

func TestSendTextRequestShape(t *testing.T) {
	f := newFake(t)
	client := newClient(t, f)

	receipt, err := client.SendText(context.Background(), "+905551234567", "Hello")
	if err != nil {
		t.Fatalf("SendText: %v", err)
	}
	if receipt.MessageID != "wamid.abc123" || !strings.Contains(string(receipt.Raw), "contacts") {
		t.Errorf("receipt = %+v", receipt)
	}

	req := f.last(t)
	if req.Method != http.MethodPost || req.Path != "/v27.0/1234567890/messages" {
		t.Errorf("method/path = %s %s", req.Method, req.Path)
	}
	if got := req.Header.Get("Authorization"); got != "Bearer "+testToken {
		t.Errorf("Authorization = %q", got)
	}
	if got := req.Header.Get("Content-Type"); got != "application/json" {
		t.Errorf("Content-Type = %q", got)
	}
	want := map[string]any{
		"messaging_product": "whatsapp", "recipient_type": "individual", "to": "+905551234567", "type": "text",
		"text": map[string]any{"body": "Hello", "preview_url": false},
	}
	if !reflect.DeepEqual(req.Body, want) {
		t.Errorf("body = %v", req.Body)
	}
}

func TestSendMessagePreviewDefaultsOn(t *testing.T) {
	f := newFake(t)
	client := newClient(t, f)

	if _, err := client.Send(context.Background(), whatsapp.Message{Text: "See https://example.com", To: "+90555"}); err != nil {
		t.Fatal(err)
	}
	text := f.last(t).Body["text"].(map[string]any)
	if text["preview_url"] != true {
		t.Errorf("preview_url = %v, want true", text["preview_url"])
	}

	if _, err := client.Send(context.Background(), whatsapp.Message{Text: "Hi", To: "+90555", NoPreview: true}); err != nil {
		t.Fatal(err)
	}
	if f.last(t).Body["text"].(map[string]any)["preview_url"] != false {
		t.Error("NoPreview must send preview_url false")
	}
}

func TestSendTemplate(t *testing.T) {
	f := newFake(t)
	client := newClient(t, f)

	_, err := client.SendTemplate(context.Background(), "+905551234567", "order_shipped", "tr", whatsapp.BodyComponent("#1234"))
	if err != nil {
		t.Fatal(err)
	}
	body := f.last(t).Body
	if body["type"] != "template" {
		t.Errorf("type = %v", body["type"])
	}
	tpl := body["template"].(map[string]any)
	if tpl["name"] != "order_shipped" || tpl["language"].(map[string]any)["code"] != "tr" {
		t.Errorf("template = %v", tpl)
	}
	comp := tpl["components"].([]any)[0].(map[string]any)
	param := comp["parameters"].([]any)[0].(map[string]any)
	if comp["type"] != "body" || param["type"] != "text" || param["text"] != "#1234" {
		t.Errorf("components = %v", tpl["components"])
	}

	// Without components the key is omitted.
	if _, err := client.SendTemplate(context.Background(), "+90555", "hello_world", "en_US"); err != nil {
		t.Fatal(err)
	}
	if _, has := f.last(t).Body["template"].(map[string]any)["components"]; has {
		t.Error("components must be omitted when empty")
	}
}

func TestSendMedia(t *testing.T) {
	ctx := context.Background()
	tests := []struct {
		name string
		call func(c *whatsapp.Client) error
		kind string
		want map[string]any
	}{
		{"image with caption", func(c *whatsapp.Client) error {
			_, err := c.SendImage(ctx, "+90555", "https://e.com/p.jpg", "Caption")
			return err
		}, "image", map[string]any{"link": "https://e.com/p.jpg", "caption": "Caption"}},
		{"image without caption", func(c *whatsapp.Client) error {
			_, err := c.SendImage(ctx, "+90555", "https://e.com/p.jpg", "")
			return err
		}, "image", map[string]any{"link": "https://e.com/p.jpg"}},
		{"document", func(c *whatsapp.Client) error {
			_, err := c.SendDocument(ctx, "+90555", "https://e.com/r.pdf", "Report", "report.pdf")
			return err
		}, "document", map[string]any{"link": "https://e.com/r.pdf", "caption": "Report", "filename": "report.pdf"}},
		{"audio has no caption", func(c *whatsapp.Client) error {
			_, err := c.SendAudio(ctx, "+90555", "https://e.com/v.mp3")
			return err
		}, "audio", map[string]any{"link": "https://e.com/v.mp3"}},
		{"video", func(c *whatsapp.Client) error {
			_, err := c.SendVideo(ctx, "+90555", "https://e.com/c.mp4", "Clip")
			return err
		}, "video", map[string]any{"link": "https://e.com/c.mp4", "caption": "Clip"}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := newFake(t)
			if err := tc.call(newClient(t, f)); err != nil {
				t.Fatal(err)
			}
			body := f.last(t).Body
			if body["type"] != tc.kind || body["to"] != "+90555" || body["messaging_product"] != "whatsapp" {
				t.Errorf("body = %v", body)
			}
			if !reflect.DeepEqual(body[tc.kind], tc.want) {
				t.Errorf("%s = %v, want %v", tc.kind, body[tc.kind], tc.want)
			}
		})
	}
}

func TestLocalValidationErrorsSkipTheNetwork(t *testing.T) {
	ctx := context.Background()
	f := newFake(t)
	client := newClient(t, f)

	tests := []struct {
		name string
		call func() error
		want error
	}{
		{"no recipient", func() error { _, err := client.Send(ctx, whatsapp.Message{Text: "x"}); return err }, whatsapp.ErrMissingRecipient},
		{"empty message", func() error { _, err := client.Send(ctx, whatsapp.Message{To: "1"}); return err }, whatsapp.ErrEmptyMessage},
		{"too long", func() error {
			_, err := client.Send(ctx, whatsapp.Message{To: "1", Text: strings.Repeat("a", whatsapp.MaxTextChars+1)})
			return err
		}, whatsapp.ErrMessageTooLong},
		{"bad template", func() error { _, err := client.SendTemplate(ctx, "1", "", "en"); return err }, whatsapp.ErrInvalidTemplate},
		{"media without link", func() error { _, err := client.SendImage(ctx, "1", " ", ""); return err }, whatsapp.ErrInvalidMedia},
		{"media without recipient", func() error { _, err := client.SendAudio(ctx, "", "https://e.com/a.mp3"); return err }, whatsapp.ErrMissingRecipient},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.call()
			if !errors.Is(err, tc.want) {
				t.Fatalf("err = %v, want %v", err, tc.want)
			}
			var p interface{ Permanent() bool }
			if !errors.As(err, &p) || !p.Permanent() {
				t.Errorf("local error %v must be permanent", err)
			}
		})
	}
	if f.count() != 0 {
		t.Errorf("%d requests reached the server", f.count())
	}
}

func TestMaxTextCharsCountsRunes(t *testing.T) {
	m := whatsapp.Message{Text: strings.Repeat("ğ", whatsapp.MaxTextChars)}
	if err := m.Validate(); err != nil {
		t.Errorf("exactly the limit in runes must pass: %v", err)
	}
}

func TestResolveRecipientOrder(t *testing.T) {
	f := newFake(t)
	tests := []struct {
		name                string
		msgTo, route, cfgTo string
		want                string
	}{
		{"message wins", "+90111", "+90222", "+90333", "+90111"},
		{"route beats config", "", "+90222", "+90333", "+90222"},
		{"config last", "", "", "+90333", "+90333"},
		{"blank route falls back", "", "   ", "+90333", "+90333"},
		{"whitespace trimmed", "", "  +90222 ", "", "+90222"},
		{"nothing", "", " ", "", ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			client := newClient(t, f, func(c *whatsapp.Config) { c.To = tc.cfgTo })
			if got := client.ResolveRecipient(tc.route, whatsapp.Message{To: tc.msgTo}); got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestDeliver(t *testing.T) {
	f := newFake(t)
	client := newClient(t, f, func(c *whatsapp.Config) { c.To = "+90333" })

	if _, err := client.Deliver(context.Background(), "+90222", whatsapp.NewTextMessage("hi")); err != nil {
		t.Fatal(err)
	}
	if f.last(t).Body["to"] != "+90222" {
		t.Errorf("to = %v", f.last(t).Body["to"])
	}
	if _, err := client.Deliver(context.Background(), "", whatsapp.NewTextMessage("hi")); err != nil {
		t.Fatal(err)
	}
	if f.last(t).Body["to"] != "+90333" {
		t.Errorf("to = %v", f.last(t).Body["to"])
	}

	bare := newClient(t, f)
	if _, err := bare.Deliver(context.Background(), "", whatsapp.NewTextMessage("hi")); !errors.Is(err, whatsapp.ErrMissingRecipient) {
		t.Errorf("err = %v", err)
	}
}

func TestAPIErrorFromMetaBody(t *testing.T) {
	body := `{"error":{"message":"(#131030) Recipient phone number not in allowed list","type":"OAuthException","code":131030,"error_subcode":2494073,"fbtrace_id":"AbCdEf"}}`
	f := newFake(t, reply{400, body})
	client := newClient(t, f)

	_, err := client.SendText(context.Background(), "+90555", "hi")
	var apiErr *whatsapp.APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("err = %v", err)
	}
	if apiErr.Code != 131030 || apiErr.SubCode != 2494073 || apiErr.FBTraceID != "AbCdEf" ||
		apiErr.Type != "OAuthException" || apiErr.HTTPStatus != 400 || !strings.Contains(apiErr.Description, "allowed list") {
		t.Errorf("apiErr = %+v", apiErr)
	}
	if !errors.Is(err, whatsapp.ErrRecipientNotAllowed) || !errors.Is(err, &whatsapp.APIError{Code: 131030}) {
		t.Error("category and exact-code matching must work")
	}
	if msg := err.Error(); !strings.Contains(msg, "131030") || !strings.Contains(msg, "AbCdEf") || !strings.Contains(msg, "2494073") {
		t.Errorf("Error() = %q", msg)
	}
	if f.count() != 1 {
		t.Errorf("non-rate-limit errors must not retry, got %d requests", f.count())
	}
}

func TestErrorBodies(t *testing.T) {
	tests := []struct {
		name      string
		reply     reply
		code      int
		status    int
		desc      string
		permanent bool
	}{
		{"error object inside a 200", reply{200, `{"error":{"message":"bad number","code":131009}}`}, 131009, 200, "bad number", true},
		{"server error without body", reply{500, ""}, 500, 500, "Unknown WhatsApp API error", false},
		{"non-JSON body", reply{502, "<html>bad gateway</html>"}, 502, 502, "Unknown WhatsApp API error", false},
		{"error without message", reply{400, `{"error":{"code":100}}`}, 100, 400, "Unknown WhatsApp API error", true},
		{"expired token", reply{401, `{"error":{"message":"Error validating access token","code":190}}`}, 190, 401, "Error validating access token", true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := newFake(t, tc.reply)
			_, err := newClient(t, f).SendText(context.Background(), "+90555", "hi")
			var apiErr *whatsapp.APIError
			if !errors.As(err, &apiErr) {
				t.Fatalf("err = %v", err)
			}
			if apiErr.Code != tc.code || apiErr.HTTPStatus != tc.status || apiErr.Description != tc.desc {
				t.Errorf("apiErr = %+v", apiErr)
			}
			if apiErr.Permanent() != tc.permanent {
				t.Errorf("Permanent() = %v", apiErr.Permanent())
			}
		})
	}
}

func TestRateLimitedRequestsAreRetried(t *testing.T) {
	f := newFake(t,
		metaError(400, 130429, "Throughput limit"),
		reply{429, ""},
		reply{200, okBody},
	)
	receipt, err := newClient(t, f).SendText(context.Background(), "+90555", "hi")
	if err != nil || receipt.MessageID != "wamid.abc123" {
		t.Fatalf("receipt %+v, err %v", receipt, err)
	}
	if f.count() != 3 {
		t.Errorf("requests = %d, want 3", f.count())
	}
}

func TestRetriesStopAfterTheConfiguredCount(t *testing.T) {
	f := newFake(t, reply{429, ""})
	client := newClient(t, f, func(c *whatsapp.Config) { c.RetryTimes = 2 })

	_, err := client.SendText(context.Background(), "+90555", "hi")
	var apiErr *whatsapp.APIError
	if !errors.As(err, &apiErr) || apiErr.Code != 429 || !errors.Is(err, whatsapp.ErrRateLimited) {
		t.Fatalf("err = %v", err)
	}
	if apiErr.Permanent() {
		t.Error("rate limits are not permanent")
	}
	if f.count() != 3 {
		t.Errorf("requests = %d, want 3 (1 + 2 retries)", f.count())
	}
}

func TestNegativeRetryTimesDisablesRetries(t *testing.T) {
	f := newFake(t, reply{429, ""})
	client := newClient(t, f, func(c *whatsapp.Config) { c.RetryTimes = -1 })

	if _, err := client.SendText(context.Background(), "+90555", "hi"); err == nil {
		t.Fatal("want error")
	}
	if f.count() != 1 {
		t.Errorf("requests = %d, want 1", f.count())
	}
}

func TestOtherRateLimitCodesAreNotRetried(t *testing.T) {
	for _, code := range []int{4, 80007} {
		f := newFake(t, metaError(400, code, "limit"))
		_, err := newClient(t, f).SendText(context.Background(), "+90555", "hi")
		if !errors.Is(err, whatsapp.ErrRateLimited) {
			t.Errorf("code %d: err = %v", code, err)
		}
		if f.count() != 1 {
			t.Errorf("code %d: requests = %d, want 1", code, f.count())
		}
	}
}

func TestInvalidTokenIsNotRetried(t *testing.T) {
	f := newFake(t, metaError(401, 190, "Error validating access token"))
	_, err := newClient(t, f).SendText(context.Background(), "+90555", "hi")
	if !errors.Is(err, whatsapp.ErrAuth) || f.count() != 1 {
		t.Errorf("err = %v, requests = %d", err, f.count())
	}
}

func TestContextCancelledDuringRetryWait(t *testing.T) {
	f := newFake(t, reply{429, ""})
	client := newClient(t, f, func(c *whatsapp.Config) { c.RetrySleep = time.Hour })

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	start := time.Now()
	_, err := client.SendText(ctx, "+90555", "hi")
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v", err)
	}
	if time.Since(start) > 5*time.Second {
		t.Error("the retry wait ignored the context")
	}
}

func TestContextCancelledBeforeSend(t *testing.T) {
	f := newFake(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := newClient(t, f).SendText(ctx, "+90555", "hi")
	if !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v", err)
	}
	if f.count() != 0 {
		t.Error("a cancelled context must not reach the server")
	}
}

func TestTokenIsRedactedFromErrors(t *testing.T) {
	f := newFake(t, metaError(401, 190, "Invalid token "+testToken+" here, "+testToken))
	_, err := newClient(t, f).SendText(context.Background(), "+90555", "hi")
	var apiErr *whatsapp.APIError
	if !errors.As(err, &apiErr) {
		t.Fatal(err)
	}
	if strings.Contains(apiErr.Description, testToken) || apiErr.Description != "Invalid token [REDACTED] here, [REDACTED]" {
		t.Errorf("Description = %q", apiErr.Description)
	}
}

func TestTransportErrorsDoNotLeakTheToken(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	url := srv.URL
	srv.Close() // connection refused

	client, err := whatsapp.New(whatsapp.Config{PhoneNumberID: testPhoneID, AccessToken: testToken}, whatsapp.WithBaseURL(url))
	if err != nil {
		t.Fatal(err)
	}
	_, err = client.SendText(context.Background(), "+90555", "hi")
	if err == nil || strings.Contains(err.Error(), testToken) || strings.Contains(err.Error(), testPhoneID) {
		t.Errorf("err = %v", err)
	}
	var apiErr *whatsapp.APIError
	if errors.As(err, &apiErr) {
		t.Error("transport failures are not APIErrors")
	}
}

func TestRequestGETSendsPayloadAsQuery(t *testing.T) {
	f := newFake(t, reply{200, `{"id":"1234567890","verified_name":"Shop"}`})
	client := newClient(t, f)

	raw, err := client.Request(context.Background(), "get", f.URL+"/v27.0/1234567890", map[string]any{"fields": "id,name", "limit": 5})
	if err != nil {
		t.Fatal(err)
	}
	req := f.last(t)
	if req.Method != http.MethodGet || req.Path != "/v27.0/1234567890" || req.Query["fields"] != "id,name" || req.Query["limit"] != "5" {
		t.Errorf("request = %+v", req)
	}
	if req.Header.Get("Authorization") != "Bearer "+testToken {
		t.Error("missing bearer token")
	}
	if !strings.Contains(string(raw), "verified_name") {
		t.Errorf("raw = %s", raw)
	}

	if _, err := client.Request(context.Background(), "GET", f.URL+"/v27.0/1234567890", nil); err != nil {
		t.Fatal(err)
	}
	if len(f.last(t).Query) != 0 {
		t.Errorf("query = %v, want none", f.last(t).Query)
	}
}

func TestRequestPOSTSendsJSON(t *testing.T) {
	f := newFake(t, reply{200, `{"success":true}`})
	if _, err := newClient(t, f).Request(context.Background(), "POST", f.URL+"/v27.0/x", map[string]any{"hello": "world", "n": 1}); err != nil {
		t.Fatal(err)
	}
	req := f.last(t)
	if req.Method != http.MethodPost || req.Body["hello"] != "world" || req.Body["n"] != float64(1) {
		t.Errorf("request = %+v", req)
	}
}

func TestSuccessWithNonJSONBody(t *testing.T) {
	f := newFake(t, reply{200, "ok"})
	receipt, err := newClient(t, f).SendText(context.Background(), "+90555", "hi")
	if err != nil || receipt.MessageID != "" || string(receipt.Raw) != "null" {
		t.Errorf("receipt %+v, err %v", receipt, err)
	}
}

func TestBaseURLTrailingSlashAndCustomVersion(t *testing.T) {
	f := newFake(t)
	client, err := whatsapp.New(whatsapp.Config{PhoneNumberID: "555", AccessToken: testToken}, whatsapp.WithBaseURL(f.URL+"/v21.0/"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.SendText(context.Background(), "+90555", "hi"); err != nil {
		t.Fatal(err)
	}
	if f.last(t).Path != "/v21.0/555/messages" {
		t.Errorf("path = %q", f.last(t).Path)
	}
}

func TestCustomHTTPClient(t *testing.T) {
	f := newFake(t)
	used := false
	hc := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		used = true
		return http.DefaultTransport.RoundTrip(r)
	})}
	client, err := whatsapp.New(whatsapp.Config{PhoneNumberID: testPhoneID, AccessToken: testToken},
		whatsapp.WithBaseURL(f.URL), whatsapp.WithHTTPClient(hc))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.SendText(context.Background(), "+90555", "hi"); err != nil || !used {
		t.Errorf("used = %v, err = %v", used, err)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestLoggerNeverSeesTextOrToken(t *testing.T) {
	f := newFake(t)
	var buf strings.Builder
	logger := slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug}))
	client, err := whatsapp.New(whatsapp.Config{PhoneNumberID: testPhoneID, AccessToken: testToken},
		whatsapp.WithBaseURL(f.URL), whatsapp.WithLogger(logger))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.SendText(context.Background(), "+90555", "secret body text"); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	if !strings.Contains(out, "[whatsapp] sending message") || strings.Contains(out, "secret body text") || strings.Contains(out, testToken) {
		t.Errorf("log = %q", out)
	}
}

func TestConcurrentUse(t *testing.T) {
	f := newFake(t)
	client := newClient(t, f)
	errs := make(chan error, 8)
	for i := range 8 {
		go func() {
			_, err := client.SendText(context.Background(), "+90555", fmt.Sprint("m", i))
			errs <- err
		}()
	}
	for range 8 {
		if err := <-errs; err != nil {
			t.Error(err)
		}
	}
}
