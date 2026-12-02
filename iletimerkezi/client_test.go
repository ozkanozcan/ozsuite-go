package iletimerkezi_test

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

	"github.com/ozkanozcan/ozsuite-go/iletimerkezi"
)

func TestNewValidatesConfig(t *testing.T) {
	tests := []struct {
		name string
		cfg  iletimerkezi.Config
		opts []iletimerkezi.Option
		is   error
	}{
		{"no key", iletimerkezi.Config{Hash: "h"}, nil, iletimerkezi.ErrMissingCredentials},
		{"no hash", iletimerkezi.Config{Key: "k"}, nil, iletimerkezi.ErrMissingCredentials},
		{"bad iys list", iletimerkezi.Config{Key: "k", Hash: "h", IYSList: "x"}, nil, iletimerkezi.ErrInvalidIYSList},
		{"negative timeout", iletimerkezi.Config{Key: "k", Hash: "h", Timeout: -1}, nil, iletimerkezi.ErrInvalidConfig},
		{"bad proxy", iletimerkezi.Config{Key: "k", Hash: "h", Proxy: "::"}, nil, iletimerkezi.ErrInvalidConfig},
		{"bad base url", iletimerkezi.Config{Key: "k", Hash: "h"}, []iletimerkezi.Option{iletimerkezi.WithBaseURL("nope")}, iletimerkezi.ErrInvalidConfig},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := iletimerkezi.New(tc.cfg, tc.opts...)
			if !errors.Is(err, iletimerkezi.ErrInvalidConfig) || !errors.Is(err, tc.is) {
				t.Errorf("New() error = %v, want ErrInvalidConfig and %v", err, tc.is)
			}
		})
	}

	if _, err := iletimerkezi.New(iletimerkezi.Config{Key: "k", Hash: "h", Proxy: "http://proxy.local:3128"}); err != nil {
		t.Errorf("valid proxy rejected: %v", err)
	}
}

func TestConfigRedactsCredentials(t *testing.T) {
	cfg := iletimerkezi.Config{Key: "s3cret-key", Hash: "s3cret-hash"}
	for _, out := range []string{fmt.Sprintf("%v", cfg), fmt.Sprintf("%+v", cfg), fmt.Sprintf("%#v", cfg), fmt.Sprint(cfg)} {
		if strings.Contains(out, "s3cret-key") || strings.Contains(out, "s3cret-hash") {
			t.Errorf("credentials leaked: %s", out)
		}
	}
}

func TestSendRequestShape(t *testing.T) {
	f := newFake(t, 200, okOrder("12323232"))
	client := newClient(t, f)

	receipt, err := client.Send(context.Background(), iletimerkezi.Message{To: "0532 123 45 67", Text: "Şifreniz: ğüşiöç"})
	if err != nil {
		t.Fatal(err)
	}
	if receipt.Code != "200" || receipt.OrderID != "12323232" || receipt.Recipients != 1 || receipt.Message != "İşlem başarılı" {
		t.Errorf("receipt = %+v", receipt)
	}

	req := f.last(t)
	if req.Method != http.MethodPost || req.Path != "/v1/send-sms/json" {
		t.Errorf("request = %s %s", req.Method, req.Path)
	}
	if got := req.Header.Get("Content-Type"); got != "application/json" {
		t.Errorf("Content-Type = %q", got)
	}
	if req.Header.Get("Authorization") != "" {
		t.Error("credentials belong in the body, not in a header")
	}
	want := map[string]any{"request": map[string]any{
		"authentication": map[string]any{"key": "the-key", "hash": "the-hash"},
		"order": map[string]any{
			"sender":       "MYBRAND",
			"sendDateTime": []any{},
			"iys":          "1",
			"iysList":      "BIREYSEL",
			"message": map[string]any{
				"text":       "Şifreniz: ğüşiöç",
				"receipents": map[string]any{"number": []any{"905321234567"}},
			},
		},
	}}
	if !reflect.DeepEqual(req.Body, want) {
		t.Errorf("body = %v, want %v", req.Body, want)
	}
}

func TestSendManyIsOneMessageWithManyRecipients(t *testing.T) {
	f := newFake(t, 200, okOrder("1"))
	receipt, err := newClient(t, f).SendMany(context.Background(), []string{"05321234567", "+905441234567"}, iletimerkezi.Message{Text: "Merhaba"})
	if err != nil {
		t.Fatal(err)
	}
	if receipt.Recipients != 2 {
		t.Errorf("receipt = %+v", receipt)
	}
	msg := f.order(t)["message"].(map[string]any)
	if got := msg["receipents"].(map[string]any)["number"]; !reflect.DeepEqual(got, []any{"905321234567", "905441234567"}) {
		t.Errorf("numbers = %v", got)
	}
}

func TestSendBulkGroupsRecipientsByText(t *testing.T) {
	f := newFake(t, 200, okOrder("1"))
	entries := []iletimerkezi.Entry{
		{To: "5321234567", Text: "Ayşe, 10 TL"},
		{To: "5441234567", Text: "Mehmet, 20 TL"},
		{To: "5331234567", Text: "Ayşe, 10 TL"},
	}

	receipt, err := newClient(t, f).SendBulk(context.Background(), entries, iletimerkezi.Options{Sender: "OTHER"})
	if err != nil {
		t.Fatal(err)
	}
	if receipt.Recipients != 3 {
		t.Errorf("Recipients = %d", receipt.Recipients)
	}
	order := f.order(t)
	if order["sender"] != "OTHER" {
		t.Errorf("sender = %v", order["sender"])
	}
	msgs := order["message"].([]any)
	if len(msgs) != 2 {
		t.Fatalf("messages = %v", msgs)
	}
	first, second := msgs[0].(map[string]any), msgs[1].(map[string]any)
	if first["text"] != "Ayşe, 10 TL" || !reflect.DeepEqual(first["receipents"].(map[string]any)["number"], []any{"905321234567", "905331234567"}) {
		t.Errorf("first = %v", first)
	}
	if second["text"] != "Mehmet, 20 TL" || !reflect.DeepEqual(second["receipents"].(map[string]any)["number"], []any{"905441234567"}) {
		t.Errorf("second = %v", second)
	}
}

func TestScheduleAndIYSOptions(t *testing.T) {
	f := newFake(t, 200, okOrder("1"))
	client := newClient(t, f)
	istanbul := time.FixedZone("x", 3*3600)

	msg := iletimerkezi.Message{To: "5321234567", Text: "hi", Options: iletimerkezi.Options{
		SendAt:  time.Date(2026, 12, 24, 9, 5, 0, 0, istanbul),
		IYS:     iletimerkezi.Bool(false),
		IYSList: iletimerkezi.IYSTradesperson,
	}}
	if _, err := client.Send(context.Background(), msg); err != nil {
		t.Fatal(err)
	}
	order := f.order(t)
	if !reflect.DeepEqual(order["sendDateTime"], []any{"24/12/2026 09:05"}) || order["iys"] != "0" || order["iysList"] != "TACIR" {
		t.Errorf("order = %v", order)
	}

	// UTC input is converted to Turkey time.
	msg.SendAt = time.Date(2026, 12, 24, 22, 30, 0, 0, time.UTC)
	if _, err := client.Send(context.Background(), msg); err != nil {
		t.Fatal(err)
	}
	if got := f.order(t)["sendDateTime"]; !reflect.DeepEqual(got, []any{"25/12/2026 01:30"}) {
		t.Errorf("sendDateTime = %v", got)
	}
}

func TestConfigDefaultsForIYS(t *testing.T) {
	f := newFake(t, 200, okOrder("1"))
	client := newClient(t, f, func(c *iletimerkezi.Config) { c.DisableIYS, c.IYSList = true, iletimerkezi.IYSTradesperson })

	if _, err := client.Send(context.Background(), iletimerkezi.Message{To: "5321234567", Text: "hi"}); err != nil {
		t.Fatal(err)
	}
	if order := f.order(t); order["iys"] != "0" || order["iysList"] != "TACIR" {
		t.Errorf("config defaults ignored: %v", order)
	}

	// A per-message value wins over the config.
	msg := iletimerkezi.Message{To: "5321234567", Text: "hi", Options: iletimerkezi.Options{IYS: iletimerkezi.Bool(true), IYSList: "bireysel"}}
	if _, err := client.Send(context.Background(), msg); err != nil {
		t.Fatal(err)
	}
	if order := f.order(t); order["iys"] != "1" || order["iysList"] != "BIREYSEL" {
		t.Errorf("per-message override ignored: %v", order)
	}
}

func TestBaseURLTrailingSlash(t *testing.T) {
	f := newFake(t, 200, okOrder("1"))
	client, err := iletimerkezi.New(iletimerkezi.Config{Key: "k", Hash: "h", Sender: "S"}, iletimerkezi.WithBaseURL(f.URL+"/"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.Send(context.Background(), iletimerkezi.Message{To: "5321234567", Text: "hi"}); err != nil {
		t.Fatal(err)
	}
	if f.last(t).Path != "/v1/send-sms/json" {
		t.Errorf("path = %s", f.last(t).Path)
	}
}

func TestLocalValidationHappensBeforeAnyRequest(t *testing.T) {
	f := newFake(t, 200, okOrder("1"))
	client := newClient(t, f)
	noSender := newClient(t, f, func(c *iletimerkezi.Config) { c.Sender = "" })
	ctx := context.Background()

	tests := []struct {
		name string
		call func() error
		want error
	}{
		{"no recipient", func() error { _, err := client.Send(ctx, iletimerkezi.Message{Text: "hi"}); return err }, iletimerkezi.ErrMissingRecipient},
		{"bad number", func() error { _, err := client.Send(ctx, iletimerkezi.Message{To: "212", Text: "hi"}); return err }, iletimerkezi.ErrInvalidPhone},
		{"empty text", func() error { _, err := client.Send(ctx, iletimerkezi.Message{To: "5321234567"}); return err }, iletimerkezi.ErrEmptyMessage},
		{"no sender", func() error {
			_, err := noSender.Send(ctx, iletimerkezi.Message{To: "5321234567", Text: "hi"})
			return err
		}, iletimerkezi.ErrMissingSender},
		{"one bad number fails all", func() error {
			_, err := client.SendMany(ctx, []string{"5321234567", "bad"}, iletimerkezi.Message{Text: "hi"})
			return err
		}, iletimerkezi.ErrInvalidPhone},
		{"no numbers", func() error { _, err := client.SendMany(ctx, nil, iletimerkezi.Message{Text: "hi"}); return err }, iletimerkezi.ErrNothingToSend},
		{"empty bulk", func() error { _, err := client.SendBulk(ctx, nil, iletimerkezi.Options{}); return err }, iletimerkezi.ErrNothingToSend},
		{"empty bulk text", func() error {
			_, err := client.SendBulk(ctx, []iletimerkezi.Entry{{To: "5321234567"}}, iletimerkezi.Options{})
			return err
		}, iletimerkezi.ErrEmptyMessage},
		{"bad iys list", func() error {
			_, err := client.Send(ctx, iletimerkezi.Message{To: "5321234567", Text: "hi", Options: iletimerkezi.Options{IYSList: "x"}})
			return err
		}, iletimerkezi.ErrInvalidIYSList},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if err := tc.call(); !errors.Is(err, tc.want) {
				t.Errorf("error = %v, want %v", err, tc.want)
			}
		})
	}
	if f.count() != 0 {
		t.Errorf("%d requests reached İleti Merkezi, want 0", f.count())
	}
}

func TestCancel(t *testing.T) {
	f := newFake(t, 200, statusBody(`"200"`))
	if err := newClient(t, f).Cancel(context.Background(), "1234567"); err != nil {
		t.Fatal(err)
	}
	req := f.last(t)
	want := map[string]any{"request": map[string]any{
		"authentication": map[string]any{"key": "the-key", "hash": "the-hash"},
		"order":          map[string]any{"id": "1234567"},
	}}
	if req.Path != "/v1/cancel-order/json" || !reflect.DeepEqual(req.Body, want) {
		t.Errorf("request = %s %v", req.Path, req.Body)
	}

	for code, is := range map[string]error{"455": iletimerkezi.ErrOrderNotFound, "456": &iletimerkezi.APIError{Code: "456"}} {
		f = newFake(t, 200, statusBody(`"`+code+`"`))
		if err := newClient(t, f).Cancel(context.Background(), "x"); !errors.Is(err, is) {
			t.Errorf("code %s: error = %v", code, err)
		}
	}
}

func TestBalance(t *testing.T) {
	f := newFake(t, 200, `{"response":{"status":{"code":200,"message":"ok"},"balance":{"amount":"12,50","sms":18343}}}`)

	b, err := newClient(t, f).Balance(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	req := f.last(t)
	want := map[string]any{"request": map[string]any{"authentication": map[string]any{"key": "the-key", "hash": "the-hash"}}}
	if req.Path != "/v1/get-balance/json" || !reflect.DeepEqual(req.Body, want) {
		t.Errorf("request = %s %v", req.Path, req.Body)
	}
	if b.Amount != 12.5 || b.SMS != 18343 {
		t.Errorf("balance = %+v", b)
	}

	f = newFake(t, 200, `{"response":{"status":{"code":"200"},"balance":{"amount":3.25,"sms":"7"}}}`)
	if b, err = newClient(t, f).Balance(context.Background()); err != nil || b.Amount != 3.25 || b.SMS != 7 {
		t.Errorf("numbers and strings: %+v, %v", b, err)
	}

	f = newFake(t, 200, statusBody(`401`))
	if _, err = newClient(t, f).Balance(context.Background()); !errors.Is(err, iletimerkezi.ErrAuth) {
		t.Errorf("error = %v", err)
	}
}

func TestSenders(t *testing.T) {
	f := newFake(t, 200, `{"response":{"status":{"code":"200"},"senders":{"sender":["MYBRAND","OTHER"]}}}`)
	senders, err := newClient(t, f).Senders(context.Background())
	if err != nil || !reflect.DeepEqual(senders, []string{"MYBRAND", "OTHER"}) {
		t.Errorf("senders = %v, %v", senders, err)
	}
	if f.last(t).Path != "/v1/get-sender/json" {
		t.Errorf("path = %s", f.last(t).Path)
	}

	// A single sender may come back as a bare string, none as nothing.
	f = newFake(t, 200, `{"response":{"status":{"code":"200"},"senders":{"sender":"ONLY"}}}`)
	if senders, err = newClient(t, f).Senders(context.Background()); err != nil || !reflect.DeepEqual(senders, []string{"ONLY"}) {
		t.Errorf("single sender = %v, %v", senders, err)
	}
	f = newFake(t, 200, `{"response":{"status":{"code":"200"}}}`)
	if senders, err = newClient(t, f).Senders(context.Background()); err != nil || len(senders) != 0 {
		t.Errorf("no senders = %v, %v", senders, err)
	}
}

func TestEveryErrorCodeComesBackAsTypedError(t *testing.T) {
	for _, code := range []string{"400", "401", "402", "403", "404", "405", "422", "450", "451", "452", "453", "454", "455",
		"456", "457", "458", "459", "460", "466", "467", "468", "469", "470", "475", "503", "999"} {
		t.Run(code, func(t *testing.T) {
			f := newFake(t, 200, `{"response":{"status":{"code":"`+code+`","message":"d"}}}`)
			_, err := newClient(t, f).Send(context.Background(), iletimerkezi.Message{To: "5321234567", Text: "hi"})

			var apiErr *iletimerkezi.APIError
			if !errors.As(err, &apiErr) {
				t.Fatalf("error = %v, want *APIError", err)
			}
			if apiErr.Code != code || apiErr.HTTPStatus != 200 || apiErr.Description != "d" {
				t.Errorf("APIError = %+v", apiErr)
			}
			if !errors.Is(err, &iletimerkezi.APIError{Code: code}) {
				t.Error("errors.Is by code failed")
			}
		})
	}
}

func TestNumericCodeAndHTTPFailures(t *testing.T) {
	f := newFake(t, 200, statusBody(`401`))
	_, err := newClient(t, f).Send(context.Background(), iletimerkezi.Message{To: "5321234567", Text: "hi"})
	if !errors.Is(err, iletimerkezi.ErrAuth) {
		t.Errorf("numeric code: %v", err)
	}

	tests := map[string]struct {
		status int
		body   string
		code   string
	}{
		"html 503":    {503, `<html>down</html>`, "503"},
		"empty 500":   {500, ``, "500"},
		"array 200":   {200, `[]`, "0"},
		"no status":   {200, `{"response":{}}`, "0"},
		"401 no body": {401, `{}`, "401"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			f := newFake(t, tc.status, tc.body)
			_, err := newClient(t, f).Send(context.Background(), iletimerkezi.Message{To: "5321234567", Text: "hi"})

			var apiErr *iletimerkezi.APIError
			if !errors.As(err, &apiErr) || apiErr.Code != tc.code || apiErr.HTTPStatus != tc.status {
				t.Fatalf("error = %v", err)
			}
		})
	}

	// An unparseable gateway answer must stay retryable.
	f = newFake(t, 502, `<html>bad gateway</html>`)
	_, err = newClient(t, f).Send(context.Background(), iletimerkezi.Message{To: "5321234567", Text: "hi"})
	if p, ok := err.(permanenter); !ok || p.Permanent() {
		t.Errorf("a gateway failure must be retryable: %v", err)
	}
}

func TestTransportErrorsAreTransientAndHideTheURL(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	url := srv.URL
	srv.Close() // connection refused

	client, err := iletimerkezi.New(iletimerkezi.Config{Key: "k", Hash: "h", Sender: "S"}, iletimerkezi.WithBaseURL(url))
	if err != nil {
		t.Fatal(err)
	}
	_, err = client.Send(context.Background(), iletimerkezi.Message{To: "5321234567", Text: "hi"})
	if err == nil {
		t.Fatal("expected a transport error")
	}
	var apiErr *iletimerkezi.APIError
	if errors.As(err, &apiErr) {
		t.Error("a transport failure is not an APIError")
	}
	if p, ok := err.(permanenter); ok && p.Permanent() {
		t.Error("transport errors must be transient")
	}
	if strings.Contains(err.Error(), url) {
		t.Errorf("error leaks the URL: %v", err)
	}
}

func TestContextCancellation(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}))
	defer srv.Close()
	defer close(release)

	client, err := iletimerkezi.New(iletimerkezi.Config{Key: "k", Hash: "h", Sender: "S"}, iletimerkezi.WithBaseURL(srv.URL))
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if _, err := client.Send(ctx, iletimerkezi.Message{To: "5321234567", Text: "hi"}); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("error = %v, want DeadlineExceeded", err)
	}

	ctx, cancel = context.WithCancel(context.Background())
	cancel()
	if err := client.Cancel(ctx, "1"); !errors.Is(err, context.Canceled) {
		t.Errorf("error = %v, want Canceled", err)
	}
	if _, err := client.Balance(ctx); !errors.Is(err, context.Canceled) {
		t.Errorf("Balance error = %v, want Canceled", err)
	}
	if _, err := client.Senders(ctx); !errors.Is(err, context.Canceled) {
		t.Errorf("Senders error = %v, want Canceled", err)
	}
}

func TestWithHTTPClient(t *testing.T) {
	f := newFake(t, 200, okOrder("1"))
	called := false
	hc := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		called = true
		return http.DefaultTransport.RoundTrip(r)
	})}

	client, err := iletimerkezi.New(iletimerkezi.Config{Key: "k", Hash: "h", Sender: "S"},
		iletimerkezi.WithBaseURL(f.URL), iletimerkezi.WithHTTPClient(hc))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.Send(context.Background(), iletimerkezi.Message{To: "5321234567", Text: "hi"}); err != nil || !called {
		t.Errorf("custom client unused: called=%v err=%v", called, err)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestLoggerNeverSeesTextNumbersOrCredentials(t *testing.T) {
	f := newFake(t, 200, okOrder("1"))
	var buf strings.Builder
	logger := slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug}))

	client, err := iletimerkezi.New(iletimerkezi.Config{Key: "secret-key", Hash: "secret-hash", Sender: "MYBRAND"},
		iletimerkezi.WithBaseURL(f.URL), iletimerkezi.WithLogger(logger))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.Send(context.Background(), iletimerkezi.Message{To: "5321234567", Text: "gizli metin"}); err != nil {
		t.Fatal(err)
	}

	out := buf.String()
	if !strings.Contains(out, "sending SMS") || !strings.Contains(out, "MYBRAND") {
		t.Errorf("no debug line: %q", out)
	}
	for _, secret := range []string{"secret-key", "secret-hash", "gizli metin", "5321234567"} {
		if strings.Contains(out, secret) {
			t.Errorf("log leaks %q: %s", secret, out)
		}
	}
}
