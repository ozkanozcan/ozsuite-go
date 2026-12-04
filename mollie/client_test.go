package mollie_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/ozkanozcan/ozsuite-go/mollie"
)

var ctx = context.Background()

func TestRequestsCarryTheKeyAUserAgentAndAnIdempotencyKey(t *testing.T) {
	f := newFake(t).on("POST /v2/payments", 201, payment("tr_7UhSN1zuXS", "open"))
	c := f.client(t)

	p := must(c.CreatePayment(ctx, mollie.CreatePayment{Amount: mollie.NewAmount("eur", "10.00"), Description: "Order", RedirectURL: "https://shop.example/r"}))
	eq(t, p.ID, "tr_7UhSN1zuXS")
	eq(t, p.CheckoutURL(), "https://www.mollie.com/checkout/select-method/7UhSN1zuXS")

	r := f.last()
	eq(t, r.Header.Get("Authorization"), "Bearer "+testKey)
	if !strings.HasPrefix(r.Header.Get("User-Agent"), "MollieLaravelGo/") || r.Header.Get("Idempotency-Key") == "" {
		t.Errorf("headers = %v", r.Header)
	}
	body := f.body(t, "POST /v2/payments")
	eq(t, body["description"], any("Order"))
	if _, set := body["customerId"]; set {
		t.Error("empty fields must be left out")
	}
}

func TestGetRequestsHaveNoIdempotencyKey(t *testing.T) {
	f := newFake(t).on("GET /v2/payments/tr_1", 200, payment("tr_1", "paid"))
	p := must(f.client(t).GetPayment(ctx, "tr_1"))
	if !p.IsPaid() || f.last().Header.Get("Idempotency-Key") != "" {
		t.Error("a GET must not carry an idempotency key")
	}
	if len(p.Raw) == 0 || p.Link("self") == "" {
		t.Error("Raw and Links must be set")
	}
}

func TestAChosenIdempotencyKeyIsSentAndCanBeTurnedOff(t *testing.T) {
	f := newFake(t).on("POST /v2/customers", 201, map[string]any{"id": "cst_1"})
	c := f.client(t)
	must(c.WithIdempotencyKey("order-12345").CreateCustomer(ctx, mollie.CreateCustomer{Name: "A"}))
	eq(t, f.last().Header.Get("Idempotency-Key"), "order-12345")

	off, _ := mollie.New(mollie.Config{Key: testKey, APIURL: f.URL, DisableIdempotency: true})
	must(off.CreateCustomer(ctx, mollie.CreateCustomer{Name: "B"}))
	eq(t, f.last().Header.Get("Idempotency-Key"), "")
	if k := mollie.GenerateIdempotencyKey(); len(k) != 36 || k[14] != '4' {
		t.Errorf("key = %q", k)
	}
}

func TestTestmodeGoesInTheQueryForGetsAndInTheBodyForPosts(t *testing.T) {
	f := newFake(t).
		on("GET /v2/payments/tr_1", 200, payment("tr_1", "open")).
		on("DELETE /v2/payments/tr_1", 200, payment("tr_1", "canceled")).
		on("POST /v2/payments", 201, payment("tr_1", "open"))
	c := f.client(t).WithToken("access_token_1").WithTestmode(true)

	must(c.GetPayment(ctx, "tr_1"))
	eq(t, f.last().Query, "testmode=true")
	eq(t, f.last().Header.Get("Authorization"), "Bearer access_token_1")
	must(c.CancelPayment(ctx, "tr_1"))
	eq(t, f.last().Query, "testmode=true")
	must(c.CreatePayment(ctx, map[string]any{"description": "x"}))
	eq(t, f.body(t, "POST /v2/payments")["testmode"], any(true))
	if !c.UsesAccessToken() || f.client(t).UsesAccessToken() {
		t.Error("UsesAccessToken")
	}
	// An explicit testmode wins.
	must(c.CreatePayment(ctx, mollie.CreatePayment{Testmode: ptr(false)}))
	eq(t, f.body(t, "POST /v2/payments")["testmode"], any(false))
}

func ptr[T any](v T) *T { return &v }

func TestARateLimitIsRetriedWithTheRetryAfterDelay(t *testing.T) {
	limited := `{"status":429,"title":"Too Many Requests","detail":"slow down"}`
	f := newFake(t)
	f.mu.Lock()
	f.routes["GET /v2/payments/tr_1"] = []reply{
		{429, limited, http.Header{"Retry-After": {"0"}}}, {429, limited, http.Header{"Retry-After": {"0"}}},
		{200, mustJSON(payment("tr_1", "paid")), nil},
	}
	f.mu.Unlock()

	p := must(f.client(t).GetPayment(ctx, "tr_1"))
	if !p.IsPaid() || f.count() != 3 {
		t.Errorf("paid=%v requests=%d", p.IsPaid(), f.count())
	}
}

func mustJSON(v any) string { return fmt.Sprint(jsonOf(v)) }

func TestALongRetryAfterIsReturnedInsteadOfWaitedFor(t *testing.T) {
	f := newFake(t)
	f.mu.Lock()
	f.routes["GET /v2/payments/tr_1"] = []reply{{429, `{"status":429,"title":"Too Many Requests","detail":"slow"}`, http.Header{"Retry-After": {"120"}}}}
	f.mu.Unlock()

	_, err := f.client(t).GetPayment(ctx, "tr_1")
	var api *mollie.APIError
	if !errors.As(err, &api) || !errors.Is(err, mollie.ErrRateLimited) || api.RetryAfter != 120*time.Second || f.count() != 1 {
		t.Fatalf("err = %v, requests = %d", err, f.count())
	}
}

func TestAPostIsRetriedWithTheSameIdempotencyKey(t *testing.T) {
	f := newFake(t)
	f.mu.Lock()
	f.routes["POST /v2/payments"] = []reply{{429, `{"status":429,"title":"x","detail":"y"}`, nil}, {201, mustJSON(payment("tr_1", "open")), nil}}
	f.mu.Unlock()
	must(f.client(t).CreatePayment(ctx, map[string]any{}))
	if f.count() != 2 || f.requests[0].Header.Get("Idempotency-Key") != f.requests[1].Header.Get("Idempotency-Key") {
		t.Errorf("requests = %d", f.count())
	}
}

func TestAPostWithoutAnIdempotencyKeyIsNeverRetried(t *testing.T) {
	f := newFake(t).on("POST /v2/payments", 429, `{"status":429,"title":"x","detail":"y"}`)
	policy := mollie.RetryPolicy{MaxRetries: 3, Strategy: mollie.Linear}
	c, _ := mollie.New(mollie.Config{Key: testKey, APIURL: f.URL, DisableIdempotency: true, Retry: &policy})
	if _, err := c.CreatePayment(ctx, map[string]any{}); !errors.Is(err, mollie.ErrRateLimited) || f.count() != 1 {
		t.Fatalf("err = %v, requests = %d", err, f.count())
	}
}

func TestValidationErrorsExposeTitleDetailFieldAndDocumentation(t *testing.T) {
	f := newFake(t).on("POST /v2/payments", 422, `{"status":422,"title":"Unprocessable Entity","detail":"The amount is higher than the maximum","field":"amount","_links":{"documentation":{"href":"https://docs.mollie.com/overview/handling-errors"}}}`)
	_, err := f.client(t).CreatePayment(ctx, map[string]any{})
	var api *mollie.APIError
	if !errors.As(err, &api) || !errors.Is(err, mollie.ErrValidation) {
		t.Fatal(err)
	}
	eq(t, api.Title, "Unprocessable Entity")
	eq(t, api.Field, "amount")
	eq(t, api.Documentation, "https://docs.mollie.com/overview/handling-errors")
	if !strings.Contains(err.Error(), "higher than the maximum") || !errors.Is(err, &mollie.APIError{Status: 422}) {
		t.Error(err)
	}
}

func TestUnauthorizedAndNotFoundAreToldApart(t *testing.T) {
	f := newFake(t).
		on("GET /v2/payments/tr_none", 404, `{"status":404,"title":"Not Found","detail":"No payment exists"}`).
		on("GET /v2/customers/cst_1", 401, "nope")
	c := f.client(t)
	if _, err := c.GetPayment(ctx, "tr_none"); !errors.Is(err, mollie.ErrNotFound) {
		t.Error(err)
	}
	_, err := c.GetCustomer(ctx, "cst_1")
	var api *mollie.APIError
	if !errors.Is(err, mollie.ErrUnauthorized) || !errors.As(err, &api) || api.Raw != "nope" {
		t.Errorf("err = %v", err)
	}
}

func TestAMissingKeyIsAConfigError(t *testing.T) {
	if _, err := mollie.New(mollie.NewConfig("  ")); !errors.Is(err, mollie.ErrConfig) {
		t.Error(err)
	}
	if _, err := mollie.New(mollie.Config{Key: "x", APIURL: "not a url"}); !errors.Is(err, mollie.ErrConfig) {
		t.Error(err)
	}
}

func TestDebugOutputNeverContainsTheKey(t *testing.T) {
	cfg := mollie.Config{Key: testKey, SigningSecrets: []string{"whsec_secret"}}
	text := fmt.Sprintf("%v %+v %#v %s", cfg, cfg, cfg, cfg)
	if strings.Contains(text, testKey) || strings.Contains(text, "whsec_secret") {
		t.Error(text)
	}
	tok := mollie.OAuthToken{AccessToken: "access_x", RefreshToken: "refresh_y"}
	if s := fmt.Sprintf("%v %#v", tok, tok); strings.Contains(s, "access_x") || strings.Contains(s, "refresh_y") {
		t.Error(s)
	}
}

func TestPagesDecodeItemsCountAndCursors(t *testing.T) {
	body := list("payments", payment("tr_1", "paid"), payment("tr_2", "open"))
	body["_links"] = map[string]any{"next": map[string]any{"href": "https://api.mollie.com/v2/payments?from=tr_3&limit=2"}, "previous": nil}
	f := newFake(t).on("GET /v2/payments", 200, body)

	page := must(f.client(t).ListPayments(ctx, mollie.NewQuery().Limit(2).Sort("asc").With("profileId", "pfl_1")))
	if page.Count != 2 || page.Items[1].ID != "tr_2" || page.NextCursor() != "tr_3" || !page.HasNext() || page.PreviousCursor() != "" {
		t.Errorf("page = %+v", page)
	}
	eq(t, f.last().Query, "limit=2&sort=asc&profileId=pfl_1")
}

func TestQueryEncodesInOrderAndReplacesDuplicates(t *testing.T) {
	q := mollie.NewQuery().From("tr_1").Limit(5).Limit(10).Embed("refunds", "chargebacks")
	eq(t, q.Encode(), "from=tr_1&limit=10&embed=refunds%2Cchargebacks")
	if !q.Has("embed") || q.Has("x") {
		t.Error("Has")
	}
}

func TestAmountsConvertToAndFromMinorUnits(t *testing.T) {
	eq(t, mollie.AmountFromMinor("eur", 1000).Value, "10.00")
	eq(t, mollie.AmountFromMinor("EUR", 5).Value, "0.05")
	eq(t, mollie.AmountFromMinor("EUR", -250).Value, "-2.50")
	eq(t, mollie.AmountFromMinor("JPY", 1500).Value, "1500")
	for value, want := range map[string]int64{"10.50": 1050, "10.5": 1050, "-1.00": -100} {
		got, ok := mollie.NewAmount("EUR", value).MinorUnits()
		if !ok || got != want {
			t.Errorf("%s = %d %v", value, got, ok)
		}
	}
	for _, bad := range []string{"10.555", "abc", "", "1.2.3"} {
		if _, ok := mollie.NewAmount("EUR", bad).MinorUnits(); ok {
			t.Errorf("%q must be invalid", bad)
		}
	}
	if n, ok := mollie.NewAmount("JPY", "1500").MinorUnits(); !ok || n != 1500 {
		t.Error("JPY")
	}
	eq(t, mollie.NewAmount("EUR", "10.00").String(), "10.00 EUR")
}

func TestTheRetryStrategiesComputeTheirDelays(t *testing.T) {
	lin := mollie.RetryPolicy{Strategy: mollie.Linear, Delay: 100 * time.Millisecond}
	eq(t, lin.Backoff(1), 100*time.Millisecond)
	eq(t, lin.Backoff(3), 300*time.Millisecond)
	exp := mollie.RetryPolicy{Strategy: mollie.Exponential, Delay: 100 * time.Millisecond, Multiplier: 2, MaxDelay: 500 * time.Millisecond}
	eq(t, exp.Backoff(1), 100*time.Millisecond)
	eq(t, exp.Backoff(3), 400*time.Millisecond)
	eq(t, exp.Backoff(4), 500*time.Millisecond)
	jit := mollie.ExponentialRetryPolicy(5, 100*time.Millisecond)
	for i := 1; i < 6; i++ {
		if d := jit.Backoff(i); d <= 0 || d > 30*time.Second {
			t.Errorf("jitter %d = %v", i, d)
		}
	}
	if d, ok := mollie.ParseRetryAfter("7"); !ok || d != 7*time.Second {
		t.Error("seconds")
	}
	if d, ok := mollie.ParseRetryAfter("Wed, 21 Oct 2015 07:28:00 GMT"); !ok || d != 0 {
		t.Error("date")
	}
	if _, ok := mollie.ParseRetryAfter("soon"); ok {
		t.Error("garbage")
	}
	if mollie.IsSafeToRetry("POST", false) || !mollie.IsSafeToRetry("POST", true) || !mollie.IsSafeToRetry("DELETE", false) {
		t.Error("IsSafeToRetry")
	}
	if _, ok := mollie.NoRetry().AfterStatus(0, true, 429, ""); ok {
		t.Error("NoRetry")
	}
}

func TestRequestReachesUnwrappedEndpoints(t *testing.T) {
	f := newFake(t).on("GET /v2/something", 200, map[string]any{"hello": "world"})
	out := must(f.client(t).Request(ctx, "GET", "v2/something", nil))
	eq(t, out["hello"], any("world"))
}

func TestIDsArePercentEncodedInPaths(t *testing.T) {
	f := newFake(t).on("GET /v2/payments/tr_1%2F..%2Fx", 200, payment("tr_1", "open"))
	must(f.client(t).GetPayment(ctx, "tr_1/../x"))
}

func TestACanceledContextStopsTheCall(t *testing.T) {
	f := newFake(t).on("GET /v2/payments/tr_1", 200, payment("tr_1", "open"))
	c, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := f.client(t).GetPayment(c, "tr_1"); !errors.Is(err, context.Canceled) {
		t.Error(err)
	}
}

func TestATransportFailureDoesNotLeakTheURL(t *testing.T) {
	policy := mollie.NoRetry()
	c, _ := mollie.New(mollie.Config{Key: testKey, APIURL: "http://127.0.0.1:1", Retry: &policy}, mollie.WithHTTPClient(&http.Client{Timeout: time.Second}))
	_, err := c.GetPayment(ctx, "tr_1")
	if err == nil || strings.Contains(err.Error(), "tr_1") || strings.Contains(err.Error(), testKey) {
		t.Errorf("err = %v", err)
	}
}
