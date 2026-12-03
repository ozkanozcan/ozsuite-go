package paypal_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/ozkanozcan/ozsuite-go/paypal"
	"github.com/ozkanozcan/ozsuite-go/paypal/paypaltest"
)

func TestIPNMessagesAreParsedInOrder(t *testing.T) {
	fields := paypal.ParseIPNMessage("txn_id=61E67681CH3238416&payer_email=a%40b.com&item_name=Two+words&x=%ZZ&y=%4&empty=&&flag")
	want := []paypal.IPNField{{"txn_id", "61E67681CH3238416"}, {"payer_email", "a@b.com"}, {"item_name", "Two words"}, {"x", "%ZZ"}, {"y", "%4"}, {"empty", ""}, {"flag", ""}}
	if len(fields) != len(want) {
		t.Fatalf("%v", fields)
	}
	for i := range want {
		if fields[i] != want[i] {
			t.Errorf("%d: %v != %v", i, fields[i], want[i])
		}
	}
}

func TestIPNVerification(t *testing.T) {
	for answer, want := range map[string]paypal.IPNStatus{"VERIFIED": paypal.IPNVerified, "INVALID\n": paypal.IPNInvalid} {
		mock := paypaltest.New()
		mock.AddRawResponse(200, nil, answer)
		client, _ := mock.Client()
		status, err := client.VerifyIPN(ctx(), "txn_id=1&payer_email=a%40b.com")
		if err != nil || status != want {
			t.Fatalf("%s: %v %v", answer, status, err)
		}
		req := mock.LastRequest()
		equal(t, req.URL.String(), "https://ipnpb.sandbox.paypal.com/cgi-bin/webscr")
		equal(t, string(req.Body), "cmd=_notify-validate&txn_id=1&payer_email=a%40b.com")
		equal(t, req.Header.Get("Content-Type"), "application/x-www-form-urlencoded")
		equal(t, req.Header.Get("Authorization"), "")
		equal(t, status.IsVerified(), want == paypal.IPNVerified)
	}

	live := paypaltest.New()
	live.AddRawResponse(200, nil, "VERIFIED")
	client, _ := live.ClientWithConfig(paypal.LiveConfig("a", "b"))
	_, _ = client.VerifyIPN(ctx(), "")
	equal(t, live.LastRequest().URL.String(), "https://ipnpb.paypal.com/cgi-bin/webscr")
	equal(t, string(live.LastRequest().Body), "cmd=_notify-validate")

	odd := paypaltest.New()
	odd.AddRawResponse(200, nil, "WHAT")
	odd.AddRawResponse(500, nil, "boom")
	client, _ = odd.Client()
	if _, err := client.VerifyIPNAt(ctx(), "https://x.test/ipn", "a=1"); !errors.Is(err, paypal.ErrDecode) {
		t.Fatal(err)
	}
	var apiErr *paypal.APIError
	if _, err := client.VerifyIPNAt(ctx(), "https://x.test/ipn", "a=1"); !errors.As(err, &apiErr) || apiErr.Status != 500 {
		t.Fatal(err)
	}
}

func TestMockClientRecordsRequestsAndQueuesAnswers(t *testing.T) {
	mock := paypaltest.New()
	mock.AddResponse(map[string]any{"id": "5O190127TN364715T", "status": "CREATED"}, 201)
	mock.AddEmptyResponse(204)
	mock.AddResponse(`{"raw":true}`, 200)
	mock.AddResponse([]byte(`{"bytes":true}`), 200)

	client, err := mock.Client()
	if err != nil {
		t.Fatal(err)
	}
	order, err := client.ShowOrderDetails(ctx(), "5O190127TN364715T")
	if err != nil {
		t.Fatal(err)
	}
	equal(t, order.Status, "CREATED")
	req := mock.LastRequest()
	equal(t, req.Path(), "/v2/checkout/orders/5O190127TN364715T")
	equal(t, req.Method, "GET")
	equal(t, req.Header.Get("Authorization"), "Bearer mock-access-token")

	if err := client.ActivatePlan(ctx(), "P1"); err != nil {
		t.Fatal(err)
	}
	out, _ := client.ShowPlanDetails(ctx(), "P1")
	equal(t, out["raw"], any(true))
	out, _ = client.ShowPlanDetails(ctx(), "P1")
	equal(t, out["bytes"], any(true))

	equal(t, mock.RequestCount(), 4)
	equal(t, mock.Remaining(), 0)
	equal(t, len(mock.Requests()), 4)
	equal(t, mock.Requests()[1].Path(), "/v1/billing/plans/P1/activate")

	// No token request was made (the mock holds a token), and an empty queue is an error.
	_, err = client.ListWebhooks(ctx())
	var terr *paypal.TransportError
	if !errors.As(err, &terr) || terr.Kind != paypal.TransportOther {
		t.Fatalf("%v", err)
	}
	contains(t, err.Error(), "no more queued responses")

	// A mock request decodes its JSON body and exposes its query.
	post := paypaltest.New().AddResponse(map[string]any{}, 200)
	c, _ := post.Client()
	_, _ = c.CreateWebhook(ctx(), "https://x.test", "A.B")
	var body map[string]any
	if err := post.LastRequest().JSON(&body); err != nil || body["url"] != "https://x.test" {
		t.Fatalf("%v %v", body, err)
	}
	post.AddResponse(map[string]any{}, 200)
	_, _ = c.WithPage(2).ListPlans(ctx())
	equal(t, post.LastRequest().Query().Get("page"), "2")
	if paypaltest.New().LastRequest() != nil {
		t.Fatal("no request yet")
	}
}

func TestDefaultHTTPClientDoesNotFollowRedirects(t *testing.T) {
	var elsewhere int
	other := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { elsewhere++ }))
	defer other.Close()
	redirecting := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL+"/stolen", http.StatusFound)
	}))
	defer redirecting.Close()

	cfg := paypal.SandboxConfig("a", "b")
	cfg.APIURL = redirecting.URL
	client, _ := paypal.New(cfg, paypal.WithRetryPolicy(paypal.NoRetry()))
	client.SetAccessToken("t", "Bearer")
	_, _ = client.ListWebhooks(ctx())
	equal(t, elsewhere, 0) // the Authorization header never leaves the API host
}
