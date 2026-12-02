package sendgrid_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ozkanozcan/ozsuite-go/sendgrid"
)

type permanenter interface{ Permanent() bool }

func TestSendRequestShapeAndReceipt(t *testing.T) {
	f := newFake(t, http.StatusAccepted, "")
	receipt, err := newClient(t, f).Send(context.Background(), basicMail())
	if err != nil {
		t.Fatal(err)
	}
	if receipt.MessageID != "msg-123" || receipt.Status != http.StatusAccepted {
		t.Errorf("receipt = %+v", receipt)
	}

	reqs := f.all()
	if len(reqs) != 1 {
		t.Fatalf("requests = %d", len(reqs))
	}
	r := reqs[0]
	if r.Method != http.MethodPost || r.Path != "/v3/mail/send" {
		t.Errorf("request = %s %s", r.Method, r.Path)
	}
	if got := r.Header.Get("Authorization"); got != "Bearer "+testKey {
		t.Errorf("Authorization = %q", got)
	}
	if got := r.Header.Get("Content-Type"); got != "application/json" {
		t.Errorf("Content-Type = %q", got)
	}
	if r.Body["subject"] != "Hello" {
		t.Errorf("body = %v", r.Body)
	}
}

func TestSendSandboxStatus200IsSuccess(t *testing.T) {
	f := newFake(t, http.StatusOK, "")
	m := basicMail()
	m.Options.Sandbox = true
	receipt, err := newClient(t, f).Send(context.Background(), m)
	if err != nil || receipt.Status != http.StatusOK {
		t.Fatalf("receipt = %+v, err = %v", receipt, err)
	}
}

func TestSendLocalValidationDoesNotCallSendGrid(t *testing.T) {
	f := newFake(t, http.StatusAccepted, "")
	m := basicMail()
	m.To = nil
	if _, err := newClient(t, f).Send(context.Background(), m); !errors.Is(err, sendgrid.ErrMissingRecipient) {
		t.Fatalf("err = %v", err)
	}
	if len(f.all()) != 0 {
		t.Error("SendGrid must not be called")
	}
}

func TestSendAPIErrors(t *testing.T) {
	const bodyJSON = `{"errors":[{"message":"The from address does not match a verified Sender Identity.","field":"from","help":"http://x"}]}`
	tests := []struct {
		status    int
		body      string
		permanent bool
		category  error
		contains  string
	}{
		{400, bodyJSON, true, sendgrid.ErrBadRequest, "verified Sender Identity. (from)"},
		{401, `{"errors":[{"message":"The provided authorization grant is invalid"}]}`, true, sendgrid.ErrAuth, "authorization grant"},
		{403, `{"errors":[{"message":"access forbidden"}]}`, true, sendgrid.ErrAuth, "access forbidden"},
		{408, "", false, nil, "Request Timeout"},
		{409, "", false, nil, "Conflict"},
		{413, `{"errors":[{"message":"Payload too large"}]}`, true, sendgrid.ErrBadRequest, "Payload too large"},
		{422, bodyJSON, true, sendgrid.ErrBadRequest, "verified"},
		{429, `{"errors":[{"message":"too many requests"}]}`, false, sendgrid.ErrRateLimited, "too many"},
		{500, "oops", false, sendgrid.ErrServer, "oops"},
		{503, "", false, sendgrid.ErrServer, "Service Unavailable"},
		{404, "<html>not json</html>", true, nil, "not json"},
	}
	for _, tt := range tests {
		t.Run(fmt.Sprint(tt.status), func(t *testing.T) {
			f := newFake(t, tt.status, tt.body)
			_, err := newClient(t, f).Send(context.Background(), basicMail())

			var api *sendgrid.APIError
			if !errors.As(err, &api) {
				t.Fatalf("err = %T %v", err, err)
			}
			if api.Status != tt.status {
				t.Errorf("Status = %d", api.Status)
			}
			if !strings.Contains(err.Error(), tt.contains) {
				t.Errorf("err = %q, want it to contain %q", err, tt.contains)
			}
			var p permanenter
			if !errors.As(err, &p) || p.Permanent() != tt.permanent {
				t.Errorf("Permanent = %v, want %v", p != nil && p.Permanent(), tt.permanent)
			}
			for _, cat := range []error{sendgrid.ErrAuth, sendgrid.ErrBadRequest, sendgrid.ErrRateLimited, sendgrid.ErrServer} {
				if got, want := errors.Is(err, cat), cat == tt.category; got != want {
					t.Errorf("errors.Is(%v) = %v, want %v", cat, got, want)
				}
			}
			if strings.Contains(err.Error(), testKey) {
				t.Error("the API key leaked into the error")
			}
		})
	}
}

func TestAPIErrorParsesItems(t *testing.T) {
	f := newFake(t, 400, `{"errors":[{"message":"a","field":"x"},{"message":"b"}]}`)
	_, err := newClient(t, f).Send(context.Background(), basicMail())

	var api *sendgrid.APIError
	if !errors.As(err, &api) || len(api.Errors) != 2 || api.Errors[0].Field != "x" || api.Errors[1].Message != "b" {
		t.Fatalf("err = %#v", err)
	}
	if api.Message() != "a (x); b" {
		t.Errorf("Message = %q", api.Message())
	}
}

func TestAPIErrorTruncatesBody(t *testing.T) {
	f := newFake(t, 500, strings.Repeat("é", 2000))
	_, err := newClient(t, f).Send(context.Background(), basicMail())

	var api *sendgrid.APIError
	if !errors.As(err, &api) || len([]rune(api.Body)) != 500 {
		t.Fatalf("body length = %d", len([]rune(api.Body)))
	}
}

func TestSendDoesNotFollowRedirects(t *testing.T) {
	var followed bool
	other := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { followed = true }))
	defer other.Close()
	redirector := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL, http.StatusTemporaryRedirect)
	}))
	defer redirector.Close()

	client, err := sendgrid.New(sendgrid.Config{APIKey: testKey}, sendgrid.WithBaseURL(redirector.URL))
	if err != nil {
		t.Fatal(err)
	}
	_, err = client.Send(context.Background(), basicMail())

	var api *sendgrid.APIError
	if !errors.As(err, &api) || api.Status != http.StatusTemporaryRedirect {
		t.Fatalf("err = %v", err)
	}
	if followed {
		t.Error("the redirect was followed")
	}
}

func TestSendContextCancellation(t *testing.T) {
	block := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-block }))
	defer srv.Close()
	defer close(block)

	client, err := sendgrid.New(sendgrid.Config{APIKey: testKey}, sendgrid.WithBaseURL(srv.URL))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	_, err = client.Send(ctx, basicMail())
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v", err)
	}
	var p permanenter
	if errors.As(err, &p) && p.Permanent() {
		t.Error("a transport failure must not be permanent")
	}
	if strings.Contains(err.Error(), testKey) {
		t.Error("the API key leaked into the error")
	}
}

func TestWithHTTPClient(t *testing.T) {
	f := newFake(t, http.StatusAccepted, "")
	used := false
	hc := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		used = true

		return http.DefaultTransport.RoundTrip(r)
	})}
	client, err := sendgrid.New(sendgrid.Config{APIKey: testKey}, sendgrid.WithBaseURL(f.URL), sendgrid.WithHTTPClient(hc))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.Send(context.Background(), basicMail()); err != nil || !used {
		t.Fatalf("used = %v, err = %v", used, err)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestNewValidatesConfig(t *testing.T) {
	tests := []struct {
		name string
		cfg  sendgrid.Config
		opts []sendgrid.Option
		want error
	}{
		{"missing key", sendgrid.Config{}, nil, sendgrid.ErrMissingAPIKey},
		{"negative timeout", sendgrid.Config{APIKey: "k", Timeout: -1}, nil, sendgrid.ErrInvalidConfig},
		{"negative connect timeout", sendgrid.Config{APIKey: "k", ConnectTimeout: -1}, nil, sendgrid.ErrInvalidConfig},
		{"bad base url", sendgrid.Config{APIKey: "k"}, []sendgrid.Option{sendgrid.WithBaseURL("not a url")}, sendgrid.ErrInvalidConfig},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := sendgrid.New(tt.cfg, tt.opts...)
			if !errors.Is(err, tt.want) || !errors.Is(err, sendgrid.ErrInvalidConfig) {
				t.Fatalf("err = %v", err)
			}
		})
	}
}

func TestNewDefaultsAndEU(t *testing.T) {
	c, err := sendgrid.New(sendgrid.Config{APIKey: "k"})
	if err != nil || c.BaseURL() != sendgrid.DefaultBaseURL {
		t.Fatalf("base = %q, err = %v", c.BaseURL(), err)
	}
	c, err = sendgrid.New(sendgrid.Config{APIKey: "k"}, sendgrid.WithBaseURL(sendgrid.EUBaseURL+"/"))
	if err != nil || c.BaseURL() != "https://api.eu.sendgrid.com" {
		t.Fatalf("base = %q, err = %v", c.BaseURL(), err)
	}
}

func TestConfigRedactsKey(t *testing.T) {
	cfg := sendgrid.Config{APIKey: "SG.super-secret"}
	for _, s := range []string{cfg.String(), fmt.Sprintf("%v", cfg), fmt.Sprintf("%+v", cfg), fmt.Sprintf("%#v", cfg)} {
		if strings.Contains(s, "super-secret") {
			t.Errorf("key leaked: %s", s)
		}
	}
}
