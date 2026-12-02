package twilio_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/ozkanozcan/ozsuite-go/twilio"
)

const okMessage = `{"sid":"SM123","status":"queued","to":"+15558675309","from":"+15550001111","error_code":null,"extra":1}`

func TestNewValidatesConfig(t *testing.T) {
	tests := []struct {
		name string
		cfg  twilio.Config
		opts []twilio.Option
		is   error
	}{
		{"nothing", twilio.Config{}, nil, twilio.ErrMissingCredentials},
		{"no sid", twilio.Config{AuthToken: "t"}, nil, twilio.ErrMissingCredentials},
		{"no token", twilio.Config{AccountSID: accountSID}, nil, twilio.ErrMissingCredentials},
		{"half api key", twilio.Config{AccountSID: accountSID, APIKeySID: "SK1"}, nil, twilio.ErrMissingCredentials},
		{"negative timeout", twilio.Config{AccountSID: accountSID, AuthToken: "t", Timeout: -1}, nil, twilio.ErrInvalidConfig},
		{"bad proxy", twilio.Config{AccountSID: accountSID, AuthToken: "t", Proxy: "::"}, nil, twilio.ErrInvalidConfig},
		{"bad base url", twilio.Config{AccountSID: accountSID, AuthToken: "t"}, []twilio.Option{twilio.WithBaseURL("nope")}, twilio.ErrInvalidConfig},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := twilio.New(tc.cfg, tc.opts...)
			if !errors.Is(err, twilio.ErrInvalidConfig) || !errors.Is(err, tc.is) {
				t.Errorf("New() error = %v, want ErrInvalidConfig and %v", err, tc.is)
			}
		})
	}

	valid := []twilio.Config{
		{AccountSID: accountSID, AuthToken: "t", Proxy: "http://proxy.local:3128"},
		{AccountSID: accountSID, APIKeySID: "SK1", APIKeySecret: "s"},
	}
	for _, cfg := range valid {
		if _, err := twilio.New(cfg); err != nil {
			t.Errorf("valid config rejected: %v", err)
		}
	}
}

func TestConfigRedactsSecrets(t *testing.T) {
	cfg := twilio.Config{AccountSID: accountSID, AuthToken: "s3cret-token", APIKeySID: "SK1", APIKeySecret: "s3cret-key"}
	for _, out := range []string{fmt.Sprintf("%v", cfg), fmt.Sprintf("%+v", cfg), fmt.Sprintf("%#v", cfg), fmt.Sprint(cfg)} {
		if strings.Contains(out, "s3cret") {
			t.Errorf("secret leaked: %s", out)
		}
	}
}

func TestSendRequestShape(t *testing.T) {
	f := newFake(t, 201, okMessage)
	client := newClient(t, f)

	res, err := client.Send(context.Background(), twilio.Message{To: "+15558675309", Body: "  Hello  "})
	if err != nil {
		t.Fatal(err)
	}
	if res.SID != "SM123" || res.Status != "queued" || res.To != "+15558675309" || res.ErrorCode != nil || !strings.Contains(string(res.Raw), `"extra":1`) {
		t.Errorf("resource = %+v", res)
	}

	req := f.last(t)
	if req.Method != http.MethodPost || req.Path != "/2010-04-01/Accounts/"+accountSID+"/Messages.json" {
		t.Errorf("request = %s %s", req.Method, req.Path)
	}
	if req.Header.Get("Authorization") != tokenAuth {
		t.Errorf("auth = %q", req.Header.Get("Authorization"))
	}
	if ct := req.Header.Get("Content-Type"); ct != "application/x-www-form-urlencoded" {
		t.Errorf("content type = %q", ct)
	}
	want := map[string]string{"To": "+15558675309", "From": "+15550001111", "Body": "Hello"}
	if len(req.Form) != len(want) {
		t.Errorf("form = %v", req.Form)
	}
	for k, v := range want {
		if req.Form.Get(k) != v {
			t.Errorf("form[%s] = %q, want %q", k, req.Form.Get(k), v)
		}
	}
}

func TestSendAPIKeyAuth(t *testing.T) {
	f := newFake(t, 201, okMessage)
	client := newClient(t, f, func(c *twilio.Config) {
		c.APIKeySID, c.APIKeySecret = "SKbbbb", "key-secret"
	})

	if _, err := client.Send(context.Background(), twilio.Message{To: "+1555", Body: "x"}); err != nil {
		t.Fatal(err)
	}
	if got := f.last(t).Header.Get("Authorization"); got != keyAuth {
		t.Errorf("auth = %q, want the API key to win over the auth token", got)
	}
	if !strings.Contains(f.last(t).Path, accountSID) {
		t.Errorf("path %q must use the account SID", f.last(t).Path)
	}
}

func TestSendOptionalParameters(t *testing.T) {
	f := newFake(t, 201, okMessage)
	client := newClient(t, f, func(c *twilio.Config) { c.ShortenURLs = true })

	_, err := client.Send(context.Background(), twilio.Message{
		To: "+15558675309", Body: "Look",
		MessagingServiceSID: "MG123",
		MediaURLs:           []string{"https://example.com/a.png", "https://example.com/b.png"},
		StatusCallback:      "https://example.com/status", ApplicationSID: "AP1",
		ForceDelivery: ptr(true), ProvideFeedback: ptr(false), SmartEncoded: ptr(true), SendAsMMS: ptr(false),
		MaxPrice: ptr(0.5), ValidityPeriod: ptr(300), Attempt: ptr(2),
		ContentRetention: "retain", AddressRetention: "obfuscate", PersistentAction: []string{"geo:1,2", "geo:3,4"},
		ScheduleType: "fixed", SendAt: "2026-12-24T09:30:00Z", RiskCheck: "disable",
	})
	if err != nil {
		t.Fatal(err)
	}

	form := f.last(t).Form
	single := map[string]string{
		"To": "+15558675309", "From": "+15550001111", "Body": "Look", "MessagingServiceSid": "MG123",
		"ShortenUrls": "true", "StatusCallback": "https://example.com/status", "ApplicationSid": "AP1",
		"ForceDelivery": "true", "ProvideFeedback": "false", "SmartEncoded": "true", "SendAsMms": "false",
		"MaxPrice": "0.5", "ValidityPeriod": "300", "Attempt": "2", "ContentRetention": "retain",
		"AddressRetention": "obfuscate", "ScheduleType": "fixed", "SendAt": "2026-12-24T09:30:00Z", "RiskCheck": "disable",
	}
	for k, v := range single {
		if form.Get(k) != v {
			t.Errorf("form[%s] = %q, want %q", k, form.Get(k), v)
		}
	}
	if got := form["MediaUrl"]; len(got) != 2 || got[0] != "https://example.com/a.png" || got[1] != "https://example.com/b.png" {
		t.Errorf("MediaUrl = %v", got)
	}
	if got := form["PersistentAction"]; len(got) != 2 {
		t.Errorf("PersistentAction = %v", got)
	}
}

func TestSendMessagingServiceFromConfig(t *testing.T) {
	f := newFake(t, 201, okMessage)
	client := newClient(t, f, func(c *twilio.Config) {
		c.From, c.MessagingServiceSID = "", "MGdefault"
	})

	if _, err := client.Send(context.Background(), twilio.Message{To: "+1555", Body: "x"}); err != nil {
		t.Fatal(err)
	}
	form := f.last(t).Form
	if form.Get("MessagingServiceSid") != "MGdefault" || form.Has("From") {
		t.Errorf("form = %v", form)
	}
}

func TestSendContentTemplate(t *testing.T) {
	f := newFake(t, 201, okMessage)
	client := newClient(t, f)

	_, err := client.Send(context.Background(), twilio.Message{
		To: "+1555", ContentSID: "HX123", ContentVariables: map[string]string{"2": "ACME", "1": "John Doe"},
	})
	if err != nil {
		t.Fatal(err)
	}
	form := f.last(t).Form
	if form.Get("ContentSid") != "HX123" || form.Get("ContentVariables") != `{"1":"John Doe","2":"ACME"}` || form.Has("Body") {
		t.Errorf("form = %v", form)
	}
}

func TestSendWhatsApp(t *testing.T) {
	f := newFake(t, 201, okMessage)
	client := newClient(t, f)

	for _, to := range []string{"+15558675309", "whatsapp:+15558675309"} {
		_, err := client.Send(context.Background(), twilio.Message{To: to, Body: "Hi", WhatsApp: true, From: "+14155238886"})
		if err != nil {
			t.Fatal(err)
		}
		form := f.last(t).Form
		if form.Get("To") != "whatsapp:+15558675309" || form.Get("From") != "whatsapp:+14155238886" {
			t.Errorf("To/From = %q / %q (prefix must be added once)", form.Get("To"), form.Get("From"))
		}
	}
}

func TestSendAlphanumericSender(t *testing.T) {
	f := newFake(t, 201, okMessage)
	client := newClient(t, f, func(c *twilio.Config) { c.AlphanumericSender = "ACME" })

	if _, err := client.Send(context.Background(), twilio.Message{To: "+1555", Body: "x", UseAlphanumericSender: true}); err != nil {
		t.Fatal(err)
	}
	if got := f.last(t).Form.Get("From"); got != "ACME" {
		t.Errorf("From = %q", got)
	}

	// Without a configured alphanumeric sender the flag falls back to the normal sender.
	client = newClient(t, f)
	if _, err := client.Send(context.Background(), twilio.Message{To: "+1555", Body: "x", UseAlphanumericSender: true}); err != nil {
		t.Fatal(err)
	}
	if got := f.last(t).Form.Get("From"); got != "+15550001111" {
		t.Errorf("From = %q", got)
	}
}

func TestDebugToReplacesTheRecipient(t *testing.T) {
	f := newFake(t, 201, okMessage)
	client := newClient(t, f, func(c *twilio.Config) { c.DebugTo = "+15559990000" })

	if _, err := client.Send(context.Background(), twilio.Message{To: "+15558675309", Body: "x"}); err != nil {
		t.Fatal(err)
	}
	if got := f.last(t).Form.Get("To"); got != "+15559990000" {
		t.Errorf("To = %q", got)
	}
	// A debug number also makes a message without recipient sendable.
	if _, err := client.Send(context.Background(), twilio.Message{Body: "x"}); err != nil {
		t.Errorf("debug recipient not used: %v", err)
	}
}

func TestSendLocalErrorsHappenBeforeTheRequest(t *testing.T) {
	f := newFake(t, 201, okMessage)
	client := newClient(t, f)
	noFrom := newClient(t, f, func(c *twilio.Config) { c.From = "" })

	tests := []struct {
		name   string
		client *twilio.Client
		msg    twilio.Message
		is     error
	}{
		{"empty", client, twilio.Message{To: "+1555"}, twilio.ErrEmptyMessage},
		{"blank body", client, twilio.Message{To: "+1555", Body: "   "}, twilio.ErrEmptyMessage},
		{"too long", client, twilio.Message{To: "+1555", Body: strings.Repeat("a", twilio.MaxBodyChars+1)}, twilio.ErrMessageTooLong},
		{"no recipient", client, twilio.Message{Body: "x"}, twilio.ErrMissingRecipient},
		{"no sender", noFrom, twilio.Message{To: "+1555", Body: "x"}, twilio.ErrMissingFrom},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := tc.client.Send(context.Background(), tc.msg)
			if !errors.Is(err, tc.is) {
				t.Fatalf("error = %v, want %v", err, tc.is)
			}
			var p interface{ Permanent() bool }
			if !errors.As(err, &p) || !p.Permanent() {
				t.Errorf("%v must be permanent", err)
			}
		})
	}
	if f.count() != 0 {
		t.Errorf("%d requests reached Twilio", f.count())
	}

	// Exactly the limit is accepted, counted in characters rather than bytes.
	if _, err := client.Send(context.Background(), twilio.Message{To: "+1555", Body: strings.Repeat("ç", twilio.MaxBodyChars)}); err != nil {
		t.Errorf("a body of exactly MaxBodyChars was refused: %v", err)
	}
	// A media-only message needs no body.
	if _, err := client.Send(context.Background(), twilio.Message{To: "+1555", MediaURLs: []string{"https://x/y.png"}}); err != nil {
		t.Errorf("media-only message refused: %v", err)
	}
}

func TestCallRequestShape(t *testing.T) {
	f := newFake(t, 201, `{"sid":"CA123","status":"queued"}`)
	client := newClient(t, f)

	res, err := client.Call(context.Background(), twilio.CallMessage{
		To: "+15558675309", URL: "https://example.com/twiml", Method: "GET",
		StatusCallback: "https://example.com/s", StatusCallbackMethod: "POST",
		FallbackURL: "https://example.com/f", FallbackMethod: "GET", ApplicationSID: "AP1",
	})
	if err != nil || res.SID != "CA123" {
		t.Fatalf("res %+v, err %v", res, err)
	}

	req := f.last(t)
	if req.Method != http.MethodPost || req.Path != "/2010-04-01/Accounts/"+accountSID+"/Calls.json" || req.Header.Get("Authorization") != tokenAuth {
		t.Errorf("request = %+v", req)
	}
	want := map[string]string{
		"To": "+15558675309", "From": "+15550001111", "Url": "https://example.com/twiml", "Method": "GET",
		"StatusCallback": "https://example.com/s", "StatusCallbackMethod": "POST",
		"FallbackUrl": "https://example.com/f", "FallbackMethod": "GET", "ApplicationSid": "AP1",
	}
	for k, v := range want {
		if req.Form.Get(k) != v {
			t.Errorf("form[%s] = %q, want %q", k, req.Form.Get(k), v)
		}
	}
}

func TestSay(t *testing.T) {
	call := twilio.Say(`Tom & "Jerry" <3 it's`)
	want := `<Response><Say>Tom &amp; &quot;Jerry&quot; &lt;3 it&apos;s</Say></Response>`
	if call.TwiML != want {
		t.Errorf("TwiML = %q", call.TwiML)
	}

	f := newFake(t, 201, `{"sid":"CA1"}`)
	call.To = "+1555"
	if _, err := newClient(t, f).Call(context.Background(), call); err != nil {
		t.Fatal(err)
	}
	if got := f.last(t).Form.Get("Twiml"); got != want {
		t.Errorf("Twiml = %q", got)
	}
}

func TestCallLocalErrors(t *testing.T) {
	f := newFake(t, 201, `{}`)
	client := newClient(t, f)
	noFrom := newClient(t, f, func(c *twilio.Config) { c.From = "" })

	tests := []struct {
		name   string
		client *twilio.Client
		call   twilio.CallMessage
		is     error
	}{
		{"no twiml", client, twilio.CallMessage{To: "+1555"}, twilio.ErrMissingTwiML},
		{"too long", client, twilio.CallMessage{To: "+1555", TwiML: strings.Repeat("a", twilio.MaxTwiMLChars+1)}, twilio.ErrTwiMLTooLong},
		{"no recipient", client, twilio.CallMessage{URL: "https://x"}, twilio.ErrMissingRecipient},
		{"no from", noFrom, twilio.CallMessage{To: "+1555", URL: "https://x"}, twilio.ErrMissingFrom},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := tc.client.Call(context.Background(), tc.call); !errors.Is(err, tc.is) {
				t.Errorf("error = %v, want %v", err, tc.is)
			}
		})
	}
	if f.count() != 0 {
		t.Errorf("%d requests reached Twilio", f.count())
	}
}

func TestFetchAccount(t *testing.T) {
	f := newFake(t, 200, `{"sid":"`+accountSID+`","friendly_name":"My Account","status":"active"}`)
	client := newClient(t, f)

	res, err := client.FetchAccount(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if res.SID != accountSID || res.FriendlyName != "My Account" || res.Status != "active" {
		t.Errorf("account = %+v", res)
	}
	req := f.last(t)
	if req.Method != http.MethodGet || req.Path != "/2010-04-01/Accounts/"+accountSID+".json" || req.Header.Get("Authorization") != tokenAuth {
		t.Errorf("request = %+v", req)
	}
	if req.Header.Get("Content-Type") != "" {
		t.Error("a GET must not send a content type")
	}
}

func TestFailedMessageResourceCarriesTheErrorCode(t *testing.T) {
	f := newFake(t, 201, `{"sid":"SM1","status":"failed","error_code":30003,"error_message":"Unreachable"}`)
	res, err := newClient(t, f).Send(context.Background(), twilio.Message{To: "+1555", Body: "x"})
	if err != nil {
		t.Fatal(err)
	}
	if res.ErrorCode == nil || *res.ErrorCode != 30003 || res.ErrorMessage != "Unreachable" {
		t.Errorf("resource = %+v", res)
	}
}

func TestAPIErrors(t *testing.T) {
	tests := []struct {
		name      string
		status    int
		body      string
		code      int
		message   string
		moreInfo  string
		is        []error
		isNot     []error
		permanent bool
		code20500 bool
	}{
		{
			name: "invalid to", status: 400, code: 21211, permanent: true,
			body:     `{"code":21211,"message":"The 'To' number +1555 is not a valid phone number.","more_info":"https://www.twilio.com/docs/errors/21211","status":400}`,
			message:  "The 'To' number +1555 is not a valid phone number.",
			moreInfo: "https://www.twilio.com/docs/errors/21211",
			is:       []error{twilio.ErrInvalidNumber, &twilio.APIError{Code: 21211}},
			isNot:    []error{twilio.ErrAuth, twilio.ErrRateLimited, &twilio.APIError{Code: 21608}},
		},
		{name: "not mobile", status: 400, code: 21614, permanent: true, body: `{"code":21614,"message":"m","status":400}`, message: "m", is: []error{twilio.ErrInvalidNumber}},
		{name: "unverified", status: 400, code: 21608, permanent: true, body: `{"code":21608,"message":"m","status":400}`, message: "m", is: []error{twilio.ErrUnverifiedNumber}},
		{name: "region", status: 400, code: 21408, permanent: true, body: `{"code":21408,"message":"m","status":400}`, message: "m", is: []error{twilio.ErrRegionDisabled}},
		{name: "opted out", status: 400, code: 21610, permanent: true, body: `{"code":21610,"message":"m","status":400}`, message: "m", is: []error{twilio.ErrOptedOut}},
		{name: "auth", status: 401, code: 20003, permanent: true, body: `{"code":20003,"message":"Authenticate","status":401}`, message: "Authenticate", is: []error{twilio.ErrAuth}, isNot: []error{twilio.ErrInvalidNumber}},
		{name: "rate limit", status: 429, code: 20429, permanent: false, body: `{"code":20429,"message":"Too Many Requests","status":429}`, message: "Too Many Requests", is: []error{twilio.ErrRateLimited}, isNot: []error{twilio.ErrAuth}},
		{name: "rate limit without code", status: 429, code: 429, permanent: false, body: `{"message":"slow down"}`, message: "slow down", is: []error{twilio.ErrRateLimited}},
		{name: "server error", status: 503, code: 503, permanent: false, body: `{"code":20500,"message":"down","status":503}`, code20500: true, message: "down"},
		{name: "html body", status: 502, code: 502, permanent: false, body: `<html>bad gateway</html>`, message: "unknown Twilio API error"},
		{name: "timeout status", status: 408, code: 408, permanent: false, body: ``, message: "unknown Twilio API error"},
		{name: "not found", status: 404, code: 20404, permanent: true, body: `{"code":20404,"message":"not found","status":404}`, message: "not found"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := newFake(t, tc.status, tc.body)
			_, err := newClient(t, f).Send(context.Background(), twilio.Message{To: "+1555", Body: "x"})

			var apiErr *twilio.APIError
			if !errors.As(err, &apiErr) {
				t.Fatalf("error = %v, want *APIError", err)
			}
			wantCode := tc.code
			if tc.code20500 {
				wantCode = 20500
			}
			if apiErr.Code != wantCode || apiErr.Message != tc.message || apiErr.MoreInfo != tc.moreInfo || apiErr.Status != tc.status {
				t.Errorf("APIError = %+v", apiErr)
			}
			if apiErr.Permanent() != tc.permanent {
				t.Errorf("Permanent() = %v, want %v", apiErr.Permanent(), tc.permanent)
			}
			for _, target := range tc.is {
				if !errors.Is(err, target) {
					t.Errorf("errors.Is(%v) = false", target)
				}
			}
			for _, target := range tc.isNot {
				if errors.Is(err, target) {
					t.Errorf("errors.Is(%v) = true", target)
				}
			}
			if !strings.Contains(err.Error(), tc.message) {
				t.Errorf("Error() = %q", err)
			}
		})
	}
}

func TestMalformedSuccessIsPermanent(t *testing.T) {
	f := newFake(t, 201, `not json`)
	_, err := newClient(t, f).Send(context.Background(), twilio.Message{To: "+1555", Body: "x"})

	var apiErr *twilio.APIError
	if !errors.As(err, &apiErr) || apiErr.Status != 201 || !apiErr.Permanent() {
		t.Errorf("error = %v; a created-but-unreadable message must not be retried", err)
	}
}

func TestFetchAccountWrongCredentials(t *testing.T) {
	f := newFake(t, 401, `{"code":20003,"message":"Authenticate","more_info":"https://www.twilio.com/docs/errors/20003","status":401}`)
	_, err := newClient(t, f).FetchAccount(context.Background())
	if !errors.Is(err, twilio.ErrAuth) {
		t.Errorf("error = %v, want ErrAuth", err)
	}
}

func TestContextCancellation(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-release }))
	t.Cleanup(srv.Close)
	t.Cleanup(func() { close(release) })

	client, err := twilio.New(twilio.Config{AccountSID: accountSID, AuthToken: authToken, From: "+1"}, twilio.WithBaseURL(srv.URL))
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	_, err = client.Send(ctx, twilio.Message{To: "+1555", Body: "x"})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("error = %v, want context.DeadlineExceeded", err)
	}
	if strings.Contains(err.Error(), srv.URL) {
		t.Errorf("error leaks the URL: %v", err)
	}

	cancelled, stop := context.WithCancel(context.Background())
	stop()
	if _, err := client.FetchAccount(cancelled); !errors.Is(err, context.Canceled) {
		t.Errorf("error = %v, want context.Canceled", err)
	}
}

func TestWithHTTPClientAndTrailingSlash(t *testing.T) {
	f := newFake(t, 201, okMessage)
	used := false
	hc := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		used = true

		return http.DefaultTransport.RoundTrip(r)
	})}

	client, err := twilio.New(twilio.Config{AccountSID: accountSID, AuthToken: authToken, From: "+1"},
		twilio.WithHTTPClient(hc), twilio.WithBaseURL(f.URL+"/"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.Send(context.Background(), twilio.Message{To: "+1555", Body: "x"}); err != nil {
		t.Fatal(err)
	}
	if !used || f.last(t).Path != "/2010-04-01/Accounts/"+accountSID+"/Messages.json" {
		t.Errorf("custom client used = %v, path = %q", used, f.last(t).Path)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestLoggerNeverLogsSecretsOrBodies(t *testing.T) {
	f := newFake(t, 201, okMessage)
	var buf bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug}))

	client, err := twilio.New(twilio.Config{AccountSID: accountSID, AuthToken: authToken, From: "+1"},
		twilio.WithBaseURL(f.URL), twilio.WithLogger(logger))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.Send(context.Background(), twilio.Message{To: "+15558675309", Body: "very secret text"}); err != nil {
		t.Fatal(err)
	}
	if _, err := client.Call(context.Background(), sayTo("+15558675309", "also secret")); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	if !strings.Contains(out, "[twilio] sending message") || !strings.Contains(out, "[twilio] placing call") {
		t.Errorf("log = %q", out)
	}
	for _, leak := range []string{authToken, "very secret", "also secret"} {
		if strings.Contains(out, leak) {
			t.Errorf("log leaks %q: %s", leak, out)
		}
	}
}

func TestMessagesRoundTripThroughJSON(t *testing.T) {
	msg := twilio.Message{
		To: "+1555", Body: "hi", WhatsApp: true, MediaURLs: []string{"https://x/y.png"},
		ContentVariables: map[string]string{"1": "a"}, MaxPrice: ptr(0.25), ForceDelivery: ptr(false), Attempt: ptr(1),
	}
	raw, err := json.Marshal(msg)
	if err != nil {
		t.Fatal(err)
	}
	var out twilio.Message
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(msg, out) {
		t.Errorf("round trip: %+v != %+v", out, msg)
	}

	call := twilio.CallMessage{To: "+1555", URL: "https://x", Method: "POST"}
	raw, _ = json.Marshal(call)
	var callOut twilio.CallMessage
	if err := json.Unmarshal(raw, &callOut); err != nil || callOut != call {
		t.Errorf("call round trip: %+v, %v", callOut, err)
	}
}

func sayTo(to, text string) twilio.CallMessage {
	call := twilio.Say(text)
	call.To = to

	return call
}
