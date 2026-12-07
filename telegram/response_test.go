package telegram_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ozkanozcan/ozsuite-go/telegram"
)

func TestRequestRawSuccessEnvelope(t *testing.T) {
	f := newFake(t, reply{200, `{"ok":true,"result":{"message_id":42},"description":"fine","future":{"a":1}}`})
	resp, err := newClient(t, f).RequestRaw(context.Background(), "sendMessage", map[string]any{"chat_id": 1})
	if err != nil {
		t.Fatal(err)
	}
	if !resp.OK || string(resp.Result) != `{"message_id":42}` || resp.Status != 200 || resp.Description != "fine" || resp.ErrorCode != 0 {
		t.Errorf("resp = %+v", resp)
	}
	if string(resp.Extra["future"]) != `{"a":1}` || len(resp.Extra) != 1 {
		t.Errorf("Extra = %v", resp.Extra)
	}
	if resp.Err() != nil {
		t.Errorf("Err = %v", resp.Err())
	}
	if req := f.last(t); req.Path != "/bot"+token+"/sendMessage" || req.Body["chat_id"] != float64(1) {
		t.Errorf("request = %+v", req)
	}

	// Scalar result, as setWebhook answers.
	f = newFake(t, reply{200, `{"ok":true,"result":true}`})
	resp, err = newClient(t, f).RequestRaw(context.Background(), "setWebhook", nil)
	if err != nil || string(resp.Result) != "true" {
		t.Errorf("resp = %+v, err = %v", resp, err)
	}
}

func TestRequestRawFailureIsNotAnError(t *testing.T) {
	f := newFake(t, reply{400, `{"ok":false,"error_code":400,"description":"Bad Request: chat not found","parameters":{"migrate_to_chat_id":-100555}}`})
	resp, err := newClient(t, f).RequestRaw(context.Background(), "sendMessage", nil)
	if err != nil {
		t.Fatalf("ok:false must be (response, nil), got %v", err)
	}
	if resp.OK || resp.ErrorCode != 400 || resp.Status != 400 || resp.Description != "Bad Request: chat not found" {
		t.Errorf("resp = %+v", resp)
	}

	var apiErr *telegram.APIError
	if !errors.As(resp.Err(), &apiErr) || apiErr.Code != 400 || apiErr.Method != "sendMessage" || apiErr.MigrateToChatID != -100555 ||
		!errors.Is(resp.Err(), telegram.ErrBadRequest) {
		t.Fatalf("Err = %#v", resp.Err())
	}

	// Request returns the same error.
	_, reqErr := newClient(t, f).Request(context.Background(), "sendMessage", nil)
	var reqAPI *telegram.APIError
	if !errors.As(reqErr, &reqAPI) || *reqAPI != *apiErr {
		t.Errorf("Request error %+v differs from Err() %+v", reqAPI, apiErr)
	}
}

func TestRequestRawErrCodeFallsBackToHTTPStatus(t *testing.T) {
	f := newFake(t, reply{502, `{"ok":false}`})
	resp, err := newClient(t, f).RequestRaw(context.Background(), "getMe", nil)
	if err != nil {
		t.Fatal(err)
	}
	var apiErr *telegram.APIError
	if !errors.As(resp.Err(), &apiErr) || apiErr.Code != 502 || apiErr.HTTPStatus != 502 || apiErr.Description != "Unknown Telegram API error" {
		t.Errorf("Err = %#v", resp.Err())
	}
}

func TestRequestRawRetryAfter(t *testing.T) {
	f := newFake(t, reply{429, `{"ok":false,"error_code":429,"description":"Too Many Requests","parameters":{"retry_after":7}}`})
	resp, err := newClient(t, f).RequestRaw(context.Background(), "sendMessage", nil)
	if err != nil {
		t.Fatal(err)
	}
	if d, ok := resp.RetryAfter(); !ok || d != 7*time.Second {
		t.Errorf("RetryAfter = %v, %v", d, ok)
	}
	var apiErr *telegram.APIError
	if !errors.As(resp.Err(), &apiErr) || apiErr.RetryAfter != 7*time.Second || !errors.Is(resp.Err(), telegram.ErrRateLimited) {
		t.Errorf("Err = %#v", resp.Err())
	}

	// An explicit zero is distinct from absent.
	f = newFake(t, reply{429, `{"ok":false,"error_code":429,"parameters":{"retry_after":0}}`})
	resp, _ = newClient(t, f).RequestRaw(context.Background(), "x", nil)
	if d, ok := resp.RetryAfter(); !ok || d != 0 {
		t.Errorf("explicit zero = %v, %v", d, ok)
	}
	f = newFake(t, reply{400, `{"ok":false,"error_code":400}`})
	resp, _ = newClient(t, f).RequestRaw(context.Background(), "x", nil)
	if _, ok := resp.RetryAfter(); ok {
		t.Error("absent retry_after reported as set")
	}
	var nilResp *telegram.APIResponse
	if _, ok := nilResp.RetryAfter(); ok || nilResp.Err() != nil {
		t.Error("nil response helpers must be safe")
	}
}

func TestRequestRawRetriesRateLimit(t *testing.T) {
	f := newFake(t,
		reply{429, `{"ok":false,"error_code":429,"description":"Too Many Requests","parameters":{"retry_after":0}}`},
		reply{429, `{"ok":false,"error_code":429,"description":"Too Many Requests"}`},
		reply{200, `{"ok":true,"result":{"message_id":9}}`},
	)
	resp, err := newClient(t, f, withRetry(3, time.Millisecond)).RequestRaw(context.Background(), "sendMessage", nil)
	if err != nil || !resp.OK || string(resp.Result) != `{"message_id":9}` || f.count() != 3 {
		t.Fatalf("resp = %+v, err = %v, requests = %d", resp, err, f.count())
	}
}

func TestRequestRawReturnsLastRateLimitWhenRetriesRunOut(t *testing.T) {
	f := newFake(t,
		reply{429, `{"ok":false,"error_code":429,"description":"first","parameters":{"retry_after":0}}`},
		reply{429, `{"ok":false,"error_code":429,"description":"last","parameters":{"retry_after":0}}`},
	)
	resp, err := newClient(t, f, withRetry(1, 0)).RequestRaw(context.Background(), "sendMessage", nil)
	if err != nil {
		t.Fatalf("exhausted retries must still return the envelope, got %v", err)
	}
	if resp.OK || resp.Description != "last" || resp.Status != 429 || f.count() != 2 {
		t.Errorf("resp = %+v, requests = %d", resp, f.count())
	}
}

func TestRequestRawRetryWaitHonorsContext(t *testing.T) {
	f := newFake(t, reply{429, `{"ok":false,"error_code":429,"parameters":{"retry_after":3600}}`})
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	_, err := newClient(t, f, withRetry(3, 0)).RequestRaw(ctx, "x", nil)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("error = %v", err)
	}
}

func TestRequestRawNotAnEnvelope(t *testing.T) {
	tests := []struct {
		name   string
		status int
		body   string
	}{
		{"html", 502, `<html>Bad Gateway</html>`},
		{"empty body", 500, ``},
		{"json array", 200, `[1,2]`},
		{"json string", 200, `"ok"`},
		{"json null", 200, `null`},
		{"object without ok", 200, `{"result":true}`},
		{"non boolean ok", 200, `{"ok":"yes","result":true}`},
		{"ok 1", 200, `{"ok":1}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFake(t, reply{tt.status, tt.body})
			resp, err := newClient(t, f).RequestRaw(context.Background(), "getMe", nil)
			var apiErr *telegram.APIError
			if resp != nil || !errors.As(err, &apiErr) || apiErr.HTTPStatus != tt.status || apiErr.Code != tt.status || apiErr.Method != "getMe" {
				t.Fatalf("resp = %+v, err = %#v", resp, err)
			}
		})
	}

	// A 429 that is not an envelope is retried like any other 429.
	f := newFake(t, reply{429, `slow down`}, reply{200, `{"ok":true,"result":1}`})
	resp, err := newClient(t, f, withRetry(1, time.Millisecond)).RequestRaw(context.Background(), "x", nil)
	if err != nil || !resp.OK || f.count() != 2 {
		t.Errorf("resp = %+v, err = %v, requests = %d", resp, err, f.count())
	}
}

func TestRequestRawNetworkError(t *testing.T) {
	dead := httptest.NewServer(http.NotFoundHandler())
	url := dead.URL
	dead.Close()
	client, _ := telegram.New(telegram.Config{Token: token}, telegram.WithBaseURL(url))

	resp, err := client.RequestRaw(context.Background(), "getMe", nil)
	var apiErr *telegram.APIError
	if resp != nil || err == nil || errors.As(err, &apiErr) {
		t.Fatalf("resp = %+v, err = %v", resp, err)
	}
	if strings.Contains(err.Error(), "AAEhBP0av28") || strings.Contains(err.Error(), "/bot") {
		t.Errorf("error leaks the URL: %v", err)
	}
}

func TestRequestRawMissingToken(t *testing.T) {
	var client telegram.Client // zero value: no config, no token
	resp, err := client.RequestRaw(context.Background(), "getMe", nil)
	if resp != nil || !errors.Is(err, telegram.ErrMissingToken) || !errors.Is(err, telegram.ErrInvalidConfig) {
		t.Errorf("resp = %+v, err = %v", resp, err)
	}
	if _, err := client.Request(context.Background(), "getMe", nil); !errors.Is(err, telegram.ErrMissingToken) {
		t.Errorf("Request err = %v", err)
	}
}

func TestRequestRawLocalErrors(t *testing.T) {
	c := newClient(t, newFake(t))
	if _, err := c.RequestRaw(context.Background(), " ", nil); !errors.Is(err, telegram.ErrMissingMethod) {
		t.Errorf("empty method: %v", err)
	}
	if _, err := c.RequestRaw(context.Background(), "x", make(chan int)); err == nil {
		t.Error("an unencodable body must be an error")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := c.RequestRaw(ctx, "x", nil); !errors.Is(err, context.Canceled) {
		t.Errorf("canceled: %v", err)
	}
}

func TestRequestRawRedactsToken(t *testing.T) {
	f := newFake(t, reply{400, `{"ok":false,"error_code":400,"description":"Bad token ` + token + ` and 123456%3AAAEhBP0av28"}`})
	resp, err := newClient(t, f).RequestRaw(context.Background(), "x", nil)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(resp.Description, "AAEhBP0av28") || !strings.Contains(resp.Description, "[REDACTED]") {
		t.Errorf("Description = %q", resp.Description)
	}
	if e := resp.Err(); strings.Contains(e.Error(), "AAEhBP0av28") {
		t.Errorf("Err leaks: %v", e)
	}
	out, _ := json.Marshal(resp)
	if strings.Contains(string(out), "AAEhBP0av28") {
		t.Errorf("JSON leaks: %s", out)
	}
}

func TestAPIResponseJSONRoundTrip(t *testing.T) {
	in := `{"description":"Too Many Requests","error_code":429,"ok":false,"parameters":{"retry_after":3},"x_extra":[1,2]}`
	f := newFake(t, reply{429, in})
	resp, err := newClient(t, f).RequestRaw(context.Background(), "x", nil)
	if err != nil {
		t.Fatal(err)
	}
	out, err := json.Marshal(resp)
	if err != nil {
		t.Fatal(err)
	}
	if string(out) != in {
		t.Errorf("marshaled = %s\nwant       %s", out, in)
	}
	if strings.Contains(strings.ToLower(string(out)), `"status"`) {
		t.Errorf("Status must not be written: %s", out)
	}

	var back telegram.APIResponse
	if err := json.Unmarshal(out, &back); err != nil || back.ErrorCode != 429 || back.Status != 0 {
		t.Errorf("back = %+v, %v", back, err)
	}
	if err := json.Unmarshal([]byte(`{"result":1}`), &back); err == nil {
		t.Error("an envelope needs a boolean ok")
	}

	// Success with a result marshals result, no failure fields.
	ok, _ := json.Marshal(&telegram.APIResponse{OK: true, Result: json.RawMessage(`{"a":1}`)})
	if string(ok) != `{"ok":true,"result":{"a":1}}` {
		t.Errorf("ok = %s", ok)
	}
}

func TestRequestStillReturnsResultAndErrors(t *testing.T) {
	// ok:true with a non-2xx status stays a failure for Request, as before.
	f := newFake(t, reply{500, `{"ok":true,"result":1}`})
	var apiErr *telegram.APIError
	if _, err := newClient(t, f).Request(context.Background(), "x", nil); !errors.As(err, &apiErr) || apiErr.Code != 500 {
		t.Errorf("error = %v", err)
	}
	f = newFake(t, reply{200, `<html>`})
	if _, err := newClient(t, f).Request(context.Background(), "x", nil); !errors.As(err, &apiErr) || apiErr.HTTPStatus != 200 {
		t.Errorf("error = %v", err)
	}
}
