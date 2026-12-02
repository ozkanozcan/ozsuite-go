package netgsm_test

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

	"github.com/ozkanozcan/ozsuite-go/netgsm"
)

func TestNewValidatesConfig(t *testing.T) {
	tests := []struct {
		name string
		cfg  netgsm.Config
		opts []netgsm.Option
		is   error
	}{
		{"no usercode", netgsm.Config{Password: "p"}, nil, netgsm.ErrMissingCredentials},
		{"no password", netgsm.Config{Usercode: "u"}, nil, netgsm.ErrMissingCredentials},
		{"bad encoding", netgsm.Config{Usercode: "u", Password: "p", Encoding: "x"}, nil, netgsm.ErrInvalidEncoding},
		{"negative timeout", netgsm.Config{Usercode: "u", Password: "p", Timeout: -1}, nil, netgsm.ErrInvalidConfig},
		{"bad proxy", netgsm.Config{Usercode: "u", Password: "p", Proxy: "::"}, nil, netgsm.ErrInvalidConfig},
		{"bad base url", netgsm.Config{Usercode: "u", Password: "p"}, []netgsm.Option{netgsm.WithBaseURL("nope")}, netgsm.ErrInvalidConfig},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := netgsm.New(tc.cfg, tc.opts...)
			if !errors.Is(err, netgsm.ErrInvalidConfig) || !errors.Is(err, tc.is) {
				t.Errorf("New() error = %v, want ErrInvalidConfig and %v", err, tc.is)
			}
		})
	}

	if _, err := netgsm.New(netgsm.Config{Usercode: "u", Password: "p", Proxy: "http://proxy.local:3128"}); err != nil {
		t.Errorf("valid proxy rejected: %v", err)
	}
}

func TestConfigRedactsPassword(t *testing.T) {
	cfg := netgsm.Config{Usercode: "u", Password: "s3cret-password"}
	for _, out := range []string{fmt.Sprintf("%v", cfg), fmt.Sprintf("%+v", cfg), fmt.Sprintf("%#v", cfg), fmt.Sprint(cfg)} {
		if strings.Contains(out, "s3cret-password") {
			t.Errorf("password leaked: %s", out)
		}
	}
}

func TestSendRequestShape(t *testing.T) {
	f := newFake(t, 200, `{"code":"00","description":"queued","jobid":"1234567"}`)
	client := newClient(t, f)

	receipt, err := client.Send(context.Background(), netgsm.Message{To: "0532 123 45 67", Text: "Şifreniz: ğüşiöç"})
	if err != nil {
		t.Fatal(err)
	}
	if receipt.Code != "00" || receipt.JobID != "1234567" || receipt.Messages != 1 || receipt.Description != "queued" {
		t.Errorf("receipt = %+v", receipt)
	}

	req := f.last(t)
	if req.Method != http.MethodPost || req.Path != "/sms/rest/v2/send" {
		t.Errorf("request = %s %s", req.Method, req.Path)
	}
	if got := req.Header.Get("Authorization"); got != basicAuth {
		t.Errorf("Authorization = %q", got)
	}
	if got := req.Header.Get("Content-Type"); got != "application/json" {
		t.Errorf("Content-Type = %q", got)
	}
	want := map[string]any{
		"msgheader": "MYBRAND",
		"encoding":  "TR",
		"messages":  []any{map[string]any{"msg": "Şifreniz: ğüşiöç", "no": "5321234567"}},
	}
	if !reflect.DeepEqual(req.Body, want) {
		t.Errorf("body = %v, want %v", req.Body, want)
	}
}

func TestSendManyMakesOneEntryPerNumber(t *testing.T) {
	f := newFake(t, 200, `{"code":"00","jobid":1}`)
	receipt, err := newClient(t, f).SendMany(context.Background(), []string{"05321234567", "+905441234567"}, netgsm.Message{Text: "Merhaba"})
	if err != nil {
		t.Fatal(err)
	}
	if receipt.Messages != 2 || receipt.JobID != "1" {
		t.Errorf("receipt = %+v", receipt)
	}
	want := []any{
		map[string]any{"msg": "Merhaba", "no": "5321234567"},
		map[string]any{"msg": "Merhaba", "no": "5441234567"},
	}
	if got := f.last(t).Body["messages"]; !reflect.DeepEqual(got, want) {
		t.Errorf("messages = %v", got)
	}
}

func TestSendBulkSendsDifferentTexts(t *testing.T) {
	f := newFake(t, 200, `{"code":"00","jobid":"9"}`)
	entries := []netgsm.Entry{{To: "5321234567", Text: "Ayşe, 10 TL"}, {To: "5441234567", Text: "Mehmet, 20 TL"}}

	receipt, err := newClient(t, f).SendBulk(context.Background(), entries, netgsm.Options{Header: "OTHER"})
	if err != nil {
		t.Fatal(err)
	}
	if receipt.Messages != 2 {
		t.Errorf("Messages = %d", receipt.Messages)
	}
	body := f.last(t).Body
	if body["msgheader"] != "OTHER" {
		t.Errorf("msgheader = %v", body["msgheader"])
	}
	msgs := body["messages"].([]any)
	if msgs[0].(map[string]any)["msg"] != "Ayşe, 10 TL" || msgs[1].(map[string]any)["no"] != "5441234567" {
		t.Errorf("messages = %v", msgs)
	}
}

func TestSendOptionalFields(t *testing.T) {
	f := newFake(t, 200, `{"code":"00"}`)
	client := newClient(t, f, func(c *netgsm.Config) {
		c.AppName, c.IYSFilter, c.PartnerCode = "shop", "11", "P1"
	})

	istanbul := time.FixedZone("x", 3*3600)
	msg := netgsm.Message{To: "5321234567", Text: "hi", Options: netgsm.Options{
		Encoding: netgsm.EncodingDefault,
		StartAt:  time.Date(2026, 12, 24, 9, 5, 0, 0, istanbul),
		StopAt:   time.Date(2026, 12, 24, 15, 0, 0, 0, time.UTC), // 18:00 in Turkey
	}}
	if _, err := client.Send(context.Background(), msg); err != nil {
		t.Fatal(err)
	}

	body := f.last(t).Body
	if _, has := body["encoding"]; has {
		t.Error("DEFAULT encoding must not send the encoding field")
	}
	for key, want := range map[string]string{
		"startdate": "241220260905", "stopdate": "241220261800", "appname": "shop", "iysfilter": "11", "partnercode": "P1",
	} {
		if body[key] != want {
			t.Errorf("%s = %v, want %s", key, body[key], want)
		}
	}

	// Per-message values override the config.
	msg.IYSFilter, msg.Encoding = "0", netgsm.EncodingTurkish
	if _, err := client.Send(context.Background(), msg); err != nil {
		t.Fatal(err)
	}
	if body := f.last(t).Body; body["iysfilter"] != "0" || body["encoding"] != "TR" {
		t.Errorf("overrides not applied: %v", body)
	}
}

func TestConfigEncodingDefault(t *testing.T) {
	f := newFake(t, 200, `{"code":"00"}`)
	client := newClient(t, f, func(c *netgsm.Config) { c.Encoding = netgsm.EncodingDefault })
	if _, err := client.Send(context.Background(), netgsm.Message{To: "5321234567", Text: "hi"}); err != nil {
		t.Fatal(err)
	}
	if _, has := f.last(t).Body["encoding"]; has {
		t.Error("config encoding DEFAULT must omit the field")
	}
}

func TestBaseURLTrailingSlash(t *testing.T) {
	f := newFake(t, 200, `{"code":"00"}`)
	client, err := netgsm.New(netgsm.Config{Usercode: "8500000000", Password: "secret-password", Header: "H"}, netgsm.WithBaseURL(f.URL+"/"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.Send(context.Background(), netgsm.Message{To: "5321234567", Text: "hi"}); err != nil {
		t.Fatal(err)
	}
	if f.last(t).Path != "/sms/rest/v2/send" {
		t.Errorf("path = %s", f.last(t).Path)
	}
}

func TestSendAcceptsCorrectedDates(t *testing.T) {
	for _, code := range []string{"01", "02"} {
		f := newFake(t, 200, fmt.Sprintf(`{"code":"%s","jobid":"5"}`, code))
		receipt, err := newClient(t, f).Send(context.Background(), netgsm.Message{To: "5321234567", Text: "hi"})
		if err != nil || receipt.Code != code {
			t.Errorf("code %s: receipt %+v, err %v", code, receipt, err)
		}
	}
}

func TestLocalValidationHappensBeforeAnyRequest(t *testing.T) {
	f := newFake(t, 200, `{"code":"00"}`)
	client := newClient(t, f)
	noHeader := newClient(t, f, func(c *netgsm.Config) { c.Header = "" })
	ctx := context.Background()

	tests := []struct {
		name string
		call func() error
		want error
	}{
		{"no recipient", func() error { _, err := client.Send(ctx, netgsm.Message{Text: "hi"}); return err }, netgsm.ErrMissingRecipient},
		{"bad number", func() error { _, err := client.Send(ctx, netgsm.Message{To: "212", Text: "hi"}); return err }, netgsm.ErrInvalidPhone},
		{"empty text", func() error { _, err := client.Send(ctx, netgsm.Message{To: "5321234567"}); return err }, netgsm.ErrEmptyMessage},
		{"no header", func() error { _, err := noHeader.Send(ctx, netgsm.Message{To: "5321234567", Text: "hi"}); return err }, netgsm.ErrMissingHeader},
		{"one bad number fails all", func() error {
			_, err := client.SendMany(ctx, []string{"5321234567", "bad"}, netgsm.Message{Text: "hi"})
			return err
		}, netgsm.ErrInvalidPhone},
		{"no numbers", func() error { _, err := client.SendMany(ctx, nil, netgsm.Message{Text: "hi"}); return err }, netgsm.ErrNothingToSend},
		{"empty bulk", func() error { _, err := client.SendBulk(ctx, nil, netgsm.Options{}); return err }, netgsm.ErrNothingToSend},
		{"empty bulk text", func() error {
			_, err := client.SendBulk(ctx, []netgsm.Entry{{To: "5321234567"}}, netgsm.Options{})
			return err
		}, netgsm.ErrEmptyMessage},
		{"bad encoding", func() error {
			_, err := client.Send(ctx, netgsm.Message{To: "5321234567", Text: "hi", Options: netgsm.Options{Encoding: "x"}})
			return err
		}, netgsm.ErrInvalidEncoding},
		{"otp bad number", func() error { _, err := client.SendOTP(ctx, "1", "123", netgsm.Options{}); return err }, netgsm.ErrInvalidPhone},
		{"otp empty text", func() error { _, err := client.SendOTP(ctx, "5321234567", "", netgsm.Options{}); return err }, netgsm.ErrEmptyMessage},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if err := tc.call(); !errors.Is(err, tc.want) {
				t.Errorf("error = %v, want %v", err, tc.want)
			}
		})
	}
	if f.count() != 0 {
		t.Errorf("%d requests reached NetGSM, want 0", f.count())
	}
}

func TestSendOTP(t *testing.T) {
	f := newFake(t, 200, `{"code":"00","jobid":"77"}`)
	client := newClient(t, f, func(c *netgsm.Config) { c.AppName = "shop" })

	receipt, err := client.SendOTP(context.Background(), "0532 123 45 67", "Kodunuz: 482913", netgsm.Options{})
	if err != nil || receipt.JobID != "77" || receipt.Messages != 1 {
		t.Fatalf("receipt %+v, err %v", receipt, err)
	}

	req := f.last(t)
	if req.Path != "/sms/rest/v2/otp" || req.Header.Get("Authorization") != basicAuth {
		t.Errorf("request = %s auth %q", req.Path, req.Header.Get("Authorization"))
	}
	want := map[string]any{"msgheader": "MYBRAND", "msg": "Kodunuz: 482913", "no": "5321234567", "appname": "shop"}
	if !reflect.DeepEqual(req.Body, want) {
		t.Errorf("body = %v", req.Body)
	}

	// OTP success requires exactly "00".
	f2 := newFake(t, 200, `{"code":"01"}`)
	if _, err := newClient(t, f2).SendOTP(context.Background(), "5321234567", "1", netgsm.Options{}); !errors.Is(err, &netgsm.APIError{Code: "01"}) {
		t.Errorf("code 01 on OTP should be an error, got %v", err)
	}
}

func TestCancel(t *testing.T) {
	f := newFake(t, 200, `{"code":"00"}`)
	if err := newClient(t, f).Cancel(context.Background(), "1234567"); err != nil {
		t.Fatal(err)
	}
	req := f.last(t)
	if req.Path != "/sms/rest/v2/cancel" || req.Body["jobid"] != "1234567" || req.Header.Get("Authorization") != basicAuth {
		t.Errorf("request = %+v", req)
	}

	f = newFake(t, 200, `{"code":"60","description":"nope"}`)
	err := newClient(t, f).Cancel(context.Background(), "missing")
	if !errors.Is(err, &netgsm.APIError{Endpoint: netgsm.EndpointCancel, Code: netgsm.CodeNotFound}) {
		t.Errorf("error = %v", err)
	}
}

func TestBalance(t *testing.T) {
	f := newFake(t, 200, `{"code":"00","balance":[{"amount":12.5,"balance_name":"SMS"},{"amount":"3,5"}]}`)
	client := newClient(t, f)

	b, err := client.Balance(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	req := f.last(t)
	if req.Path != "/balance" || req.Header.Get("Authorization") != "" {
		t.Errorf("balance must use body credentials, got %s auth %q", req.Path, req.Header.Get("Authorization"))
	}
	if req.Body["usercode"] != "8500000000" || req.Body["password"] != "secret-password" || req.Body["stip"] != float64(2) {
		t.Errorf("body = %v", req.Body)
	}
	if len(b.Entries) != 2 || b.Entries[0].Name != "SMS" || b.Total() != 16 || !strings.Contains(string(b.Raw), "balance_name") {
		t.Errorf("balance = %+v", b)
	}

	if _, err := client.Packages(context.Background()); err != nil {
		t.Fatal(err)
	}
	if f.last(t).Body["stip"] != float64(1) {
		t.Errorf("Packages should send stip 1")
	}

	// A bare amount, and a response with no code at all, are accepted.
	f = newFake(t, 200, `{"balance":"42.25"}`)
	b, err = newClient(t, f).Balance(context.Background())
	if err != nil || len(b.Entries) != 1 || b.Entries[0].Amount != 42.25 {
		t.Errorf("bare amount: %+v, %v", b, err)
	}

	// An error code is an APIError.
	f = newFake(t, 200, `{"code":"30"}`)
	if _, err = newClient(t, f).Balance(context.Background()); !errors.Is(err, netgsm.ErrAuth) {
		t.Errorf("error = %v", err)
	}
}

func TestEveryErrorCodeComesBackAsTypedError(t *testing.T) {
	for _, code := range []string{"20", "30", "40", "41", "50", "51", "52", "60", "70", "80", "85", "100", "101", "5000", "999"} {
		t.Run(code, func(t *testing.T) {
			f := newFake(t, 200, fmt.Sprintf(`{"code":"%s","description":"d"}`, code))
			_, err := newClient(t, f).Send(context.Background(), netgsm.Message{To: "5321234567", Text: "hi"})

			var apiErr *netgsm.APIError
			if !errors.As(err, &apiErr) {
				t.Fatalf("error = %v, want *APIError", err)
			}
			if apiErr.Code != code || apiErr.Endpoint != netgsm.EndpointSend || apiErr.HTTPStatus != 200 || apiErr.Description != "d" {
				t.Errorf("APIError = %+v", apiErr)
			}
			if !errors.Is(err, &netgsm.APIError{Code: code}) {
				t.Error("errors.Is by code failed")
			}
		})
	}
}

func TestNumericCodeAndHTTPFailures(t *testing.T) {
	f := newFake(t, 200, `{"code":30}`)
	_, err := newClient(t, f).Send(context.Background(), netgsm.Message{To: "5321234567", Text: "hi"})
	if !errors.Is(err, netgsm.ErrAuth) {
		t.Errorf("numeric code: %v", err)
	}

	for name, tc := range map[string]struct {
		status int
		body   string
	}{"html 502": {502, `<html>bad gateway</html>`}, "empty 500": {500, ``}, "array": {200, `[]`}} {
		t.Run(name, func(t *testing.T) {
			f := newFake(t, tc.status, tc.body)
			_, err := newClient(t, f).Send(context.Background(), netgsm.Message{To: "5321234567", Text: "hi"})

			var apiErr *netgsm.APIError
			if !errors.As(err, &apiErr) || apiErr.Code != netgsm.CodeUndefined || apiErr.HTTPStatus != tc.status {
				t.Fatalf("error = %v", err)
			}
			if apiErr.Permanent() {
				t.Error("a gateway failure must be retryable")
			}
		})
	}
}

func TestTransportErrorsAreTransientAndHideTheURL(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	url := srv.URL
	srv.Close() // connection refused

	client, err := netgsm.New(netgsm.Config{Usercode: "u", Password: "p", Header: "H"}, netgsm.WithBaseURL(url))
	if err != nil {
		t.Fatal(err)
	}
	_, err = client.Send(context.Background(), netgsm.Message{To: "5321234567", Text: "hi"})
	if err == nil {
		t.Fatal("expected a transport error")
	}
	var apiErr *netgsm.APIError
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

	client, err := netgsm.New(netgsm.Config{Usercode: "u", Password: "p", Header: "H"}, netgsm.WithBaseURL(srv.URL))
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if _, err := client.Send(ctx, netgsm.Message{To: "5321234567", Text: "hi"}); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("error = %v, want DeadlineExceeded", err)
	}

	ctx, cancel = context.WithCancel(context.Background())
	cancel()
	if err := client.Cancel(ctx, "1"); !errors.Is(err, context.Canceled) {
		t.Errorf("error = %v, want Canceled", err)
	}
}

func TestWithHTTPClient(t *testing.T) {
	f := newFake(t, 200, `{"code":"00"}`)
	called := false
	hc := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		called = true
		return http.DefaultTransport.RoundTrip(r)
	})}

	client, err := netgsm.New(netgsm.Config{Usercode: "u", Password: "p", Header: "H"}, netgsm.WithBaseURL(f.URL), netgsm.WithHTTPClient(hc))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.Send(context.Background(), netgsm.Message{To: "5321234567", Text: "hi"}); err != nil || !called {
		t.Errorf("custom client unused: called=%v err=%v", called, err)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestLoggerNeverSeesTextOrPassword(t *testing.T) {
	f := newFake(t, 200, `{"code":"00"}`)
	var buf strings.Builder
	logger := slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug}))

	client, err := netgsm.New(netgsm.Config{Usercode: "8500000000", Password: "secret-password", Header: "MYBRAND"},
		netgsm.WithBaseURL(f.URL), netgsm.WithLogger(logger))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.Send(context.Background(), netgsm.Message{To: "5321234567", Text: "gizli metin"}); err != nil {
		t.Fatal(err)
	}

	out := buf.String()
	if !strings.Contains(out, "sending SMS") || !strings.Contains(out, "MYBRAND") {
		t.Errorf("no debug line: %q", out)
	}
	for _, secret := range []string{"secret-password", "gizli metin", "5321234567"} {
		if strings.Contains(out, secret) {
			t.Errorf("log leaks %q: %s", secret, out)
		}
	}
}
