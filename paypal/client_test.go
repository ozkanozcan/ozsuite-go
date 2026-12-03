package paypal_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ozkanozcan/ozsuite-go/paypal"
	"github.com/ozkanozcan/ozsuite-go/paypal/paypaltest"
)

func TestConfigValidation(t *testing.T) {
	if _, err := paypal.New(paypal.DefaultConfig()); !errors.Is(err, paypal.ErrConfig) {
		t.Fatalf("missing credentials: %v", err)
	}
	cfg := paypal.SandboxConfig("id", "secret")
	cfg.Currency = "XYZ"
	if _, err := paypal.New(cfg); !errors.Is(err, paypal.ErrConfig) {
		t.Fatalf("bad currency: %v", err)
	}
	live := paypal.LiveConfig("id", "")
	if err := live.Validate(); err == nil || !strings.Contains(err.Error(), "client_secret missing from the live configuration") {
		t.Fatalf("live: %v", err)
	}
	cfg = paypal.SandboxConfig("id", "secret")
	cfg.Currency = " eur "
	client, err := paypal.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	equal(t, client.Currency(), "EUR")
	equal(t, client.BaseURL(), paypal.SandboxAPIURL)
	equal(t, paypal.ParseMode("SANDBOX"), paypal.ModeSandbox)
	equal(t, paypal.ParseMode("anything"), paypal.ModeLive)
	equal(t, paypal.ParseMode(""), paypal.ModeLive)
	equal(t, paypal.LiveConfig("a", "b").BaseURL(), paypal.LiveAPIURL)
	equal(t, paypal.NormalizePaymentAction("Sale"), "CAPTURE")
	equal(t, paypal.NormalizePaymentAction("Authorization"), "AUTHORIZE")
	equal(t, paypal.NormalizePaymentAction("order"), "AUTHORIZE")
	// Secrets never reach fmt output.
	out := fmt.Sprintf("%v %+v %#v", paypal.SandboxConfig("id", "s3cret-value"), paypal.Credentials{ClientSecret: "s3cret-value"}, paypal.AccessToken{AccessToken: "tok-secret"})
	if strings.Contains(out, "s3cret-value") || strings.Contains(out, "tok-secret") {
		t.Fatalf("secret leaked: %s", out)
	}
}

func TestTokenIsFetchedOnceCachedAndSentAsBearer(t *testing.T) {
	f := newFake(t, nil)
	client := newClient(t, f)

	for range 3 {
		if _, err := client.ListWebhooks(ctx()); err != nil {
			t.Fatal(err)
		}
	}
	equal(t, int(f.tokens.Load()), 1)
	req := f.last(t)
	equal(t, req.Header.Get("Authorization"), "Bearer tok-1")
	equal(t, req.Header.Get("Accept"), "application/json")
	equal(t, req.Header.Get("Accept-Language"), "en_US")

	var tokenReq rec
	for _, r := range f.reqs {
		if r.Path == "/v1/oauth2/token" {
			tokenReq = r
		}
	}
	equal(t, tokenReq.Method, "POST")
	// client-id:client-secret
	equal(t, tokenReq.Header.Get("Authorization"), "Basic Y2xpZW50LWlkOmNsaWVudC1zZWNyZXQ=")
	equal(t, string(tokenReq.Body), "grant_type=client_credentials")
	equal(t, tokenReq.Header.Get("Content-Type"), "application/x-www-form-urlencoded")

	token, ok := client.CachedAccessToken()
	if !ok || token.AppID != "APP-TEST" {
		t.Fatalf("cached token: %v %v", token, ok)
	}
	equal(t, client.AppID(), "APP-TEST")
	client.ForgetAccessToken()
	if _, ok := client.CachedAccessToken(); ok {
		t.Fatal("token was not forgotten")
	}
}

func TestTokenIsRefreshedBeforeItExpires(t *testing.T) {
	f := newFake(t, nil)
	f.tokenExpires = 30 // inside the 60 second margin: stale at once
	client := newClient(t, f)

	_, _ = client.ListWebhooks(ctx())
	_, _ = client.ListWebhooks(ctx())
	equal(t, int(f.tokens.Load()), 2)
}

func TestConcurrentCallsFetchOneToken(t *testing.T) {
	f := newFake(t, nil)
	client := newClient(t, f)

	var wg sync.WaitGroup
	for range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := client.ListWebhooks(ctx()); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	equal(t, int(f.tokens.Load()), 1)
}

func TestUnauthorizedRefreshesTheTokenOnce(t *testing.T) {
	f := newFake(t, func(n int, r rec) (int, string) {
		if n == 1 {
			return 401, `{"name":"AUTHENTICATION_FAILURE","message":"Authentication failed"}`
		}

		return 200, `{"ok":true}`
	})
	client := newClient(t, f)

	out, err := client.ListWebhooks(ctx())
	if err != nil || out["ok"] != true {
		t.Fatalf("%v %v", out, err)
	}
	equal(t, int(f.tokens.Load()), 2)
	equal(t, f.last(t).Header.Get("Authorization"), "Bearer tok-2")

	// A second 401 is final.
	f2 := newFake(t, func(int, rec) (int, string) { return 401, `{"name":"AUTHENTICATION_FAILURE","message":"no"}` })
	_, err = newClient(t, f2).ListWebhooks(ctx())
	if !errors.Is(err, paypal.ErrUnauthorized) {
		t.Fatalf("%v", err)
	}
	equal(t, int(f2.tokens.Load()), 2)
}

func TestTokenSetByHandIsNeverRefreshed(t *testing.T) {
	f := newFake(t, func(int, rec) (int, string) { return 401, `{"name":"AUTHENTICATION_FAILURE","message":"no"}` })
	client := newClient(t, f)
	client.SetAccessToken("my-token", "Bearer")

	if _, err := client.ListWebhooks(ctx()); !errors.Is(err, paypal.ErrUnauthorized) {
		t.Fatal(err)
	}
	equal(t, int(f.tokens.Load()), 0)
	equal(t, f.last(t).Header.Get("Authorization"), "Bearer my-token")
}

func TestInvalidClientIsAnAPIError(t *testing.T) {
	srv := newFake(t, nil)
	srv.Close()
	f := newFake(t, nil)
	_ = f
	mock := paypaltest.New()
	mock.AddResponse(map[string]any{"error": "invalid_client", "error_description": "Client Authentication failed"}, 401)
	client, _ := paypal.New(paypal.SandboxConfig("a", "b"), paypal.WithHTTPClient(mock), paypal.WithRetryPolicy(paypal.NoRetry()))
	_, err := client.GetAccessToken(ctx())
	var apiErr *paypal.APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("%v", err)
	}
	equal(t, apiErr.Name, "invalid_client")
	equal(t, apiErr.Message, "Client Authentication failed")
	equal(t, apiErr.Status, 401)
}

func TestAPIErrorsCarryPayPalDetails(t *testing.T) {
	f := newFake(t, func(int, rec) (int, string) {
		return 422, `{"name":"UNPROCESSABLE_ENTITY","message":"The requested action could not be performed.","debug_id":"abc123",` +
			`"details":[{"issue":"INSTRUMENT_DECLINED","description":"declined"}],` +
			`"links":[{"href":"https://developer.paypal.com/docs/api/orders/v2/#error-INSTRUMENT_DECLINED","rel":"information_link"}]}`
	})
	client := newClient(t, f)

	_, err := client.CapturePaymentOrder(ctx(), "ORD-1", nil)
	var apiErr *paypal.APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("%v", err)
	}
	equal(t, apiErr.Status, 422)
	equal(t, apiErr.Issue(), "INSTRUMENT_DECLINED")
	equal(t, apiErr.DebugID, "abc123")
	contains(t, apiErr.InformationLink(), "INSTRUMENT_DECLINED")
	contains(t, err.Error(), "UNPROCESSABLE_ENTITY")
	contains(t, err.Error(), "debug_id abc123")
	if !errors.Is(err, paypal.ErrUnprocessable) || errors.Is(err, paypal.ErrNotFound) {
		t.Fatal("category sentinels")
	}
	if !errors.Is(err, &paypal.APIError{Status: 422}) {
		t.Fatal("status match")
	}
	equal(t, len(apiErr.Details()), 1)
}

func TestAPIErrorFallbacks(t *testing.T) {
	f := newFake(t, func(int, rec) (int, string) { return 404, "plain text" })
	_, err := newClient(t, f).ShowOrderDetails(ctx(), "x")
	var apiErr *paypal.APIError
	if !errors.As(err, &apiErr) {
		t.Fatal(err)
	}
	equal(t, apiErr.Name, "HTTP_404")
	equal(t, apiErr.Message, "plain text")
	if !errors.Is(err, paypal.ErrNotFound) {
		t.Fatal("not found")
	}

	// The debug id header is used when the body has none.
	mock := paypaltest.New()
	mock.AddRawResponse(500, http.Header{"Paypal-Debug-Id": {"hdr-id"}}, `{}`)
	client, _ := mock.Client()
	_, err = client.ListWebhooks(ctx())
	errors.As(err, &apiErr)
	equal(t, apiErr.DebugID, "hdr-id")
	equal(t, apiErr.Message, "PayPal returned an error without a message")
}

func TestRetries(t *testing.T) {
	t.Run("GET is retried on 5xx", func(t *testing.T) {
		f := newFake(t, func(n int, _ rec) (int, string) {
			if n < 3 {
				return 503, `{"name":"SERVICE_UNAVAILABLE","message":"busy"}`
			}

			return 200, `{"id":"ORD-1"}`
		})
		order, err := newClient(t, f).ShowOrderDetails(ctx(), "ORD-1")
		if err != nil {
			t.Fatal(err)
		}
		equal(t, order.ID, "ORD-1")
		equal(t, len(f.api()), 3)
	})
	t.Run("gives up after max retries", func(t *testing.T) {
		f := newFake(t, func(int, rec) (int, string) { return 500, `{"name":"INTERNAL_SERVER_ERROR","message":"x"}` })
		_, err := newClient(t, f).ShowOrderDetails(ctx(), "ORD-1")
		if err == nil {
			t.Fatal("want an error")
		}
		equal(t, len(f.api()), 3) // first attempt + 2 retries
	})
	t.Run("POST without an idempotency key is not retried", func(t *testing.T) {
		f := newFake(t, func(int, rec) (int, string) { return 503, `{"name":"X","message":"x"}` })
		_, err := newClient(t, f).CapturePaymentOrder(ctx(), "ORD-1", nil)
		if err == nil {
			t.Fatal("want an error")
		}
		equal(t, len(f.api()), 1)
	})
	t.Run("POST with an idempotency key is retried with the same key", func(t *testing.T) {
		f := newFake(t, func(n int, _ rec) (int, string) {
			if n == 1 {
				return 503, `{"name":"X","message":"x"}`
			}

			return 201, `{"id":"ORD-1","status":"COMPLETED"}`
		})
		order, err := newClient(t, f).WithIdempotencyKey("key-1").CapturePaymentOrder(ctx(), "ORD-1", nil)
		if err != nil || !order.IsCompleted() {
			t.Fatalf("%v %v", order, err)
		}
		reqs := f.api()
		equal(t, len(reqs), 2)
		equal(t, reqs[0].Header.Get("PayPal-Request-Id"), "key-1")
		equal(t, reqs[1].Header.Get("PayPal-Request-Id"), "key-1")
	})
	t.Run("429 honors Retry-After", func(t *testing.T) {
		mock := paypaltest.New()
		mock.AddRawResponse(429, http.Header{"Retry-After": {"0"}}, `{"name":"RATE_LIMIT_REACHED","message":"slow"}`)
		mock.AddResponse(map[string]any{"ok": true}, 200)
		client, err := mock.ClientWithConfig(paypal.SandboxConfig("a", "b"))
		if err != nil {
			t.Fatal(err)
		}
		_ = client
		retrying, _ := paypal.New(paypal.SandboxConfig("a", "b"), paypal.WithHTTPClient(mock), paypal.WithRetryPolicy(fastRetry(2)), paypal.WithoutCredentialCheck())
		retrying.SetAccessToken("t", "Bearer")
		if _, err := retrying.ListWebhooks(ctx()); err != nil {
			t.Fatal(err)
		}
		equal(t, mock.RequestCount(), 2)
	})
	t.Run("a long Retry-After fails at once", func(t *testing.T) {
		mock := paypaltest.New()
		mock.AddRawResponse(429, http.Header{"Retry-After": {"3600"}}, `{"name":"RATE_LIMIT_REACHED","message":"slow"}`)
		retrying, _ := paypal.New(paypal.SandboxConfig("a", "b"), paypal.WithHTTPClient(mock), paypal.WithRetryPolicy(fastRetry(2)), paypal.WithoutCredentialCheck())
		retrying.SetAccessToken("t", "Bearer")
		_, err := retrying.ListWebhooks(ctx())
		if !errors.Is(err, paypal.ErrRateLimited) {
			t.Fatal(err)
		}
		equal(t, mock.RequestCount(), 1)
	})
	t.Run("connection errors are retried even for POST, timeouts only for safe requests", func(t *testing.T) {
		mock := paypaltest.New()
		mock.AddError(&paypal.TransportError{Kind: paypal.TransportConnect, Err: errors.New("refused")})
		mock.AddResponse(map[string]any{"id": "ORD-1"}, 201)
		client, _ := paypal.New(paypal.SandboxConfig("a", "b"), paypal.WithHTTPClient(mock), paypal.WithRetryPolicy(fastRetry(2)), paypal.WithoutCredentialCheck())
		client.SetAccessToken("t", "Bearer")
		if _, err := client.CreateOrder(ctx(), paypal.Object{}); err != nil {
			t.Fatal(err)
		}

		timeouts := paypaltest.New()
		timeouts.AddError(&paypal.TransportError{Kind: paypal.TransportTimeout, Err: errors.New("slow")})
		client, _ = paypal.New(paypal.SandboxConfig("a", "b"), paypal.WithHTTPClient(timeouts), paypal.WithRetryPolicy(fastRetry(2)), paypal.WithoutCredentialCheck())
		client.SetAccessToken("t", "Bearer")
		var terr *paypal.TransportError
		if _, err := client.CreateOrder(ctx(), paypal.Object{}); !errors.As(err, &terr) || terr.Kind != paypal.TransportTimeout {
			t.Fatalf("%v", err)
		}
		equal(t, timeouts.RequestCount(), 1)
	})
	t.Run("a cancelled context stops the retries", func(t *testing.T) {
		f := newFake(t, func(int, rec) (int, string) { return 503, `{}` })
		c, cancel := context.WithCancel(ctx())
		cancel()
		_, err := newClient(t, f).ShowOrderDetails(c, "x")
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("%v", err)
		}
	})
}

func TestRetryPolicyDelays(t *testing.T) {
	p := paypal.NewRetryPolicy(3)
	equal(t, p.Backoff(1), 500*time.Millisecond)
	equal(t, p.Backoff(2), time.Second)
	equal(t, p.Backoff(3), 2*time.Second)
	equal(t, p.Backoff(10), 8*time.Second)
	if _, ok := p.AfterStatus(3, true, 500, ""); ok {
		t.Fatal("retries exhausted")
	}
	if d, ok := p.AfterStatus(0, true, 429, "2"); !ok || d != 2*time.Second {
		t.Fatalf("%v %v", d, ok)
	}
	if _, ok := p.AfterStatus(0, true, 400, ""); ok {
		t.Fatal("400 is final")
	}
	if !paypal.IsSafeToRetry("get", false, "/v1/x") || paypal.IsSafeToRetry("POST", false, "/v1/x") ||
		!paypal.IsSafeToRetry("PATCH", true, "/v1/x") || !paypal.IsSafeToRetry("POST", false, "/v1/oauth2/token") {
		t.Fatal("IsSafeToRetry")
	}
	if d, ok := paypal.ParseRetryAfter("7"); !ok || d != 7*time.Second {
		t.Fatal("seconds")
	}
	if d, ok := paypal.ParseRetryAfter(time.Now().Add(5 * time.Second).UTC().Format(http.TimeFormat)); !ok || d > 6*time.Second {
		t.Fatalf("date %v", d)
	}
	if _, ok := paypal.ParseRetryAfter("soon"); ok {
		t.Fatal("garbage")
	}
}

func TestHandlesDoNotShareSettings(t *testing.T) {
	f := newFake(t, nil)
	base := newClient(t, f)

	eur, err := base.WithCurrency("eur")
	if err != nil {
		t.Fatal(err)
	}
	equal(t, eur.Currency(), "EUR")
	equal(t, base.Currency(), "USD")
	if _, err := base.WithCurrency("ZZZ"); !errors.Is(err, paypal.ErrConfig) {
		t.Fatal(err)
	}

	paged := base.WithPage(2).WithPageSize(50).WithTotals(false)
	equal(t, paged.Page(), 2)
	equal(t, paged.PageSize(), 50)
	equal(t, base.Page(), 1)
	equal(t, base.PageSize(), 20)
	equal(t, base.WithPage(-3).Page(), 1)

	withHeader := base.WithHeader("Prefer", "return=representation").WithHeader("prefer", "return=minimal")
	equal(t, withHeader.RequestHeader("PREFER"), "return=minimal")
	equal(t, base.RequestHeader("Prefer"), "")
	_, _ = withHeader.WithPartnerAttributionID("BN-1").WithHeaders(map[string]string{"X-A": "1"}).ListWebhooks(ctx())
	req := f.last(t)
	equal(t, req.Header.Get("Prefer"), "return=minimal")
	equal(t, req.Header.Get("PayPal-Partner-Attribution-Id"), "BN-1")
	equal(t, req.Header.Get("X-A"), "1")

	key := base.WithIdempotencyKey("")
	if !key.HasIdempotencyKey() || base.HasIdempotencyKey() {
		t.Fatal("idempotency key")
	}
	if g := key.RequestHeader("PayPal-Request-Id"); len(g) != 36 || g[14] != '4' {
		t.Fatalf("not a uuid v4: %q", g)
	}
	if paypal.GenerateIdempotencyKey() == paypal.GenerateIdempotencyKey() {
		t.Fatal("keys repeat")
	}
}

func TestRequestAndSendRaw(t *testing.T) {
	f := newFake(t, func(int, rec) (int, string) { return 200, `{"id":"X-1","n":3}` })
	client := newClient(t, f)

	out, err := client.SendRaw(ctx(), "post", "/v1/custom/thing", map[string]any{"a": 1})
	if err != nil {
		t.Fatal(err)
	}
	equal(t, out["id"], any("X-1"))
	req := f.last(t)
	equal(t, req.Method, "POST")
	equal(t, req.Path, "/v1/custom/thing")
	equal(t, req.Header.Get("Content-Type"), "application/json")

	var typed paypal.Order
	if err := client.Request(ctx(), "GET", "v2/checkout/orders/X-1", nil, &typed); err != nil {
		t.Fatal(err)
	}
	equal(t, typed.ID, "X-1")
	contains(t, string(typed.Raw()), `"n":3`)
	var n float64
	if err := typed.Field("n", &n); err != nil || n != 3 {
		t.Fatalf("%v %v", n, err)
	}
	if err := typed.Field("missing", &n); !errors.Is(err, paypal.ErrDecode) {
		t.Fatal(err)
	}
}

func TestPathSegmentsAreEncodedAndEmptyBodiesDecode(t *testing.T) {
	f := newFake(t, func(int, rec) (int, string) { return 204, "" })
	client := newClient(t, f)
	if err := client.DeleteWebhook(ctx(), "a/b c?d"); err != nil {
		t.Fatal(err)
	}
	equal(t, f.last(t).Path, "/v1/notifications/webhooks/a/b c?d")
	// The escaped form went on the wire.
	out, err := client.ShowWebhookDetails(ctx(), "x")
	if err != nil || len(out) != 0 {
		t.Fatalf("%v %v", out, err)
	}
}

func TestBadJSONAnswerIsADecodeError(t *testing.T) {
	f := newFake(t, func(int, rec) (int, string) { return 200, "<html>" })
	_, err := newClient(t, f).ShowOrderDetails(ctx(), "x")
	if !errors.Is(err, paypal.ErrDecode) {
		t.Fatal(err)
	}
}
