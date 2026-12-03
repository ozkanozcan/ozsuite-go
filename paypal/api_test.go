package paypal_test

import (
	"encoding/json"
	"reflect"
	"testing"
	"time"

	"github.com/ozkanozcan/ozsuite-go/paypal"
)

type endpoint struct {
	name   string
	call   func(c *paypal.Client) error
	method string
	path   string
	query  string // exact raw query, "" for none
	body   string // expected JSON, "" for no body
}

func sameJSON(t *testing.T, got []byte, want string) {
	t.Helper()
	var g, w any
	if err := json.Unmarshal(got, &g); err != nil {
		t.Fatalf("body %q: %v", got, err)
	}
	if err := json.Unmarshal([]byte(want), &w); err != nil {
		t.Fatalf("expectation %q: %v", want, err)
	}
	if !reflect.DeepEqual(g, w) {
		t.Fatalf("body\n got %s\nwant %s", got, want)
	}
}

func runEndpoints(t *testing.T, cases []endpoint, setup ...func(*paypal.Client) *paypal.Client) {
	t.Helper()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFake(t, nil)
			client := newClient(t, f)
			for _, s := range setup {
				client = s(client)
			}
			if err := tc.call(client); err != nil {
				t.Fatal(err)
			}
			req := f.last(t)
			equal(t, req.Method, tc.method)
			equal(t, req.Path, tc.path)
			equal(t, req.Query, tc.query)
			if tc.body == "" {
				equal(t, len(req.Body), 0)
			} else {
				sameJSON(t, req.Body, tc.body)
			}
		})
	}
}

// discard turns any (value, error) call into its error.
func discard[T any](_ T, err error) error { return err }

var (
	t0 = time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	t1 = time.Date(2026, 1, 9, 10, 0, 0, 0, time.UTC)
)

func TestOrdersAPI(t *testing.T) {
	runEndpoints(t, []endpoint{
		{"create", func(c *paypal.Client) error { return discard(c.CreateOrder(ctx(), paypal.Object{"intent": "CAPTURE"})) },
			"POST", "/v2/checkout/orders", "", `{"intent":"CAPTURE"}`},
		{"show with fields", func(c *paypal.Client) error { return discard(c.ShowOrderDetails(ctx(), "O 1", "payment_source", "id")) },
			"GET", "/v2/checkout/orders/O 1", "fields=payment_source%2Cid", ""},
		{"show", func(c *paypal.Client) error { return discard(c.ShowOrderDetails(ctx(), "O1")) },
			"GET", "/v2/checkout/orders/O1", "", ""},
		{"update", func(c *paypal.Client) error {
			return c.UpdateOrder(ctx(), "O1", []paypal.Object{{"op": "replace", "path": "/x", "value": 1}})
		}, "PATCH", "/v2/checkout/orders/O1", "", `[{"op":"replace","path":"/x","value":1}]`},
		{"confirm", func(c *paypal.Client) error { return discard(c.ConfirmOrder(ctx(), "O1", paypal.Object{"a": 1})) },
			"POST", "/v2/checkout/orders/O1/confirm-payment-source", "", `{"a":1}`},
		{"authorize without body sends {}", func(c *paypal.Client) error { return discard(c.AuthorizePaymentOrder(ctx(), "O1", nil)) },
			"POST", "/v2/checkout/orders/O1/authorize", "", `{}`},
		{"capture with body", func(c *paypal.Client) error {
			return discard(c.CapturePaymentOrder(ctx(), "O1", paypal.Object{"payment_source": paypal.Object{"card": 1}}))
		}, "POST", "/v2/checkout/orders/O1/capture", "", `{"payment_source":{"card":1}}`},
		{"add tracking", func(c *paypal.Client) error {
			return discard(c.AddTrackingForOrder(ctx(), "O1", paypal.Object{"tracking_number": "T"}))
		},
			"POST", "/v2/checkout/orders/O1/track", "", `{"tracking_number":"T"}`},
		{"update tracking", func(c *paypal.Client) error {
			return c.UpdateTrackingForOrder(ctx(), "O1", "T1", []paypal.Object{{"op": "add", "path": "/notify_payer", "value": true}})
		}, "PATCH", "/v2/checkout/orders/O1/trackers/T1", "", `[{"op":"add","path":"/notify_payer","value":true}]`},
		{"cancel tracking", func(c *paypal.Client) error { return c.CancelTrackingForOrder(ctx(), "O1", "T1") },
			"PATCH", "/v2/checkout/orders/O1/trackers/T1", "", `[{"op":"replace","path":"/status","value":"CANCELLED"}]`},
	})
}

func TestCreateOrderBuildsFromTypedRequest(t *testing.T) {
	f := newFake(t, func(int, rec) (int, string) {
		return 201, `{"id":"5O190127TN364715T","status":"PAYER_ACTION_REQUIRED","links":[{"href":"https://pp/self","rel":"self"},{"href":"https://pp/approve","rel":"payer-action","method":"GET"}],"extra_field":{"a":1}}`
	})
	client := newClient(t, f)

	money, err := paypal.NewMoney("19.99", "usd")
	if err != nil {
		t.Fatal(err)
	}
	unit := paypal.NewPurchaseUnit(money)
	unit.ReferenceID = "cart-42"
	unit.Items = []paypal.Object{{"name": "Shirt"}}
	unit.Extra = paypal.Object{"payee": paypal.Object{"email_address": "m@x.test"}, "reference_id": "ignored"}
	req := paypal.CaptureOrderRequest().AddPurchaseUnit(unit)
	req.Extra = paypal.Object{"application_context": paypal.Object{"brand_name": "Acme"}}

	order, err := client.CreateOrder(ctx(), req)
	if err != nil {
		t.Fatal(err)
	}
	equal(t, order.ApproveLink(), "https://pp/approve")
	var extra map[string]int
	if err := order.Field("extra_field", &extra); err != nil || extra["a"] != 1 {
		t.Fatalf("%v %v", extra, err)
	}
	sameJSON(t, f.last(t).Body, `{
		"intent":"CAPTURE",
		"application_context":{"brand_name":"Acme"},
		"purchase_units":[{"amount":{"currency_code":"USD","value":"19.99"},"reference_id":"cart-42","items":[{"name":"Shirt"}],"payee":{"email_address":"m@x.test"}}]
	}`)
}

func TestOrderAccessors(t *testing.T) {
	f := newFake(t, func(int, rec) (int, string) {
		return 201, `{"id":"O1","status":"COMPLETED","purchase_units":[{"payments":{"authorizations":[{"id":"AUTH-1"}],"captures":[{"id":"CAP-1","status":"COMPLETED","amount":{"currency_code":"USD","value":"10.00"},"final_capture":true}]}}]}`
	})
	order, err := newClient(t, f).CapturePaymentOrder(ctx(), "O1", nil)
	if err != nil {
		t.Fatal(err)
	}
	equal(t, order.CaptureID(), "CAP-1")
	equal(t, order.AuthorizationID(), "AUTH-1")
	equal(t, order.Capture().Amount.String(), "10.00 USD")
	if !*order.Capture().FinalCapture || !order.IsCompleted() {
		t.Fatal("flags")
	}
	empty := &paypal.Order{}
	equal(t, empty.CaptureID(), "")
	equal(t, empty.AuthorizationID(), "")
	equal(t, empty.ApproveLink(), "")
}

func TestOrderWithPaymentSourceSendsAnIdempotencyKey(t *testing.T) {
	f := newFake(t, nil)
	client := newClient(t, f)
	source := paypal.NewPaymentSource().PayPal(paypal.Object{}).ExperienceContext(paypal.NewExperienceContext().BrandName("Acme").UserAction("PAY_NOW").Locale("en-US").
		ReturnAndCancelURL("https://acme.test/ok", "https://acme.test/cancel").Set("bogus", 1))

	if _, err := client.CreateOrderWithPaymentSource(ctx(), paypal.Object{"intent": "CAPTURE"}, source); err != nil {
		t.Fatal(err)
	}
	req := f.last(t)
	if len(req.Header.Get("PayPal-Request-Id")) != 36 {
		t.Fatalf("request id: %q", req.Header.Get("PayPal-Request-Id"))
	}
	sameJSON(t, req.Body, `{"intent":"CAPTURE","payment_source":{"paypal":{"experience_context":{
		"brand_name":"Acme","user_action":"PAY_NOW","locale":"en-US","return_url":"https://acme.test/ok","cancel_url":"https://acme.test/cancel"}}}}`)

	// An existing key is kept, and an empty source sends no payment_source and no key.
	_, _ = client.WithIdempotencyKey("mine").CreateOrderWithPaymentSource(ctx(), paypal.Object{}, source)
	equal(t, f.last(t).Header.Get("PayPal-Request-Id"), "mine")
	_, _ = client.CreateOrderWithPaymentSource(ctx(), paypal.Object{"intent": "CAPTURE"}, paypal.NewPaymentSource())
	equal(t, f.last(t).Header.Get("PayPal-Request-Id"), "")
	sameJSON(t, f.last(t).Body, `{"intent":"CAPTURE"}`)
}

func TestSetupOrderConfirmation(t *testing.T) {
	f := newFake(t, nil)
	client := newClient(t, f)
	source := paypal.NewPaymentSource().Card(paypal.Object{"number": "4111"}).CardVaulting("ON_SUCCESS")
	if _, err := client.SetupOrderConfirmation(ctx(), "O1", source, "ORDER_COMPLETE_ON_PAYMENT_APPROVAL"); err != nil {
		t.Fatal(err)
	}
	sameJSON(t, f.last(t).Body, `{"payment_source":{"card":{"number":"4111","attributes":{"vault":{"store_in_vault":"ON_SUCCESS"}}}},"processing_instruction":"ORDER_COMPLETE_ON_PAYMENT_APPROVAL"}`)
	equal(t, f.last(t).Path, "/v2/checkout/orders/O1/confirm-payment-source")
}

func TestPaymentsAPI(t *testing.T) {
	runEndpoints(t, []endpoint{
		{"show authorization", func(c *paypal.Client) error { return discard(c.ShowAuthorizedPaymentDetails(ctx(), "A1")) },
			"GET", "/v2/payments/authorizations/A1", "", ""},
		{"capture authorization", func(c *paypal.Client) error {
			return discard(c.CaptureAuthorizedPayment(ctx(), "A1", "INV-1", "10.5", "thanks", true))
		}, "POST", "/v2/payments/authorizations/A1/capture", "",
			`{"amount":{"currency_code":"USD","value":"10.50"},"invoice_id":"INV-1","note_to_payer":"thanks","final_capture":true}`},
		{"capture authorization minimal", func(c *paypal.Client) error {
			return discard(c.CaptureAuthorizedPayment(ctx(), "A1", "", "5", "", false))
		}, "POST", "/v2/payments/authorizations/A1/capture", "", `{"amount":{"currency_code":"USD","value":"5.00"},"final_capture":false}`},
		{"reauthorize", func(c *paypal.Client) error { return discard(c.ReauthorizeAuthorizedPayment(ctx(), "A1", "7.777")) },
			"POST", "/v2/payments/authorizations/A1/reauthorize", "", `{"amount":{"currency_code":"USD","value":"7.78"}}`},
		{"void", func(c *paypal.Client) error { return discard(c.VoidAuthorizedPayment(ctx(), "A1")) },
			"POST", "/v2/payments/authorizations/A1/void", "", ""},
		{"show capture", func(c *paypal.Client) error { return discard(c.ShowCapturedPaymentDetails(ctx(), "C1")) },
			"GET", "/v2/payments/captures/C1", "", ""},
		{"refund", func(c *paypal.Client) error {
			return discard(c.RefundCapturedPayment(ctx(), "C1", "INV-1", "5.25", "sorry"))
		},
			"POST", "/v2/payments/captures/C1/refund", "", `{"amount":{"currency_code":"USD","value":"5.25"},"invoice_id":"INV-1","note_to_payer":"sorry"}`},
		{"refund in full", func(c *paypal.Client) error { return discard(c.RefundCapturedPaymentInFull(ctx(), "C1", "", "")) },
			"POST", "/v2/payments/captures/C1/refund", "", `{}`},
		{"show refund", func(c *paypal.Client) error { return discard(c.ShowRefundDetails(ctx(), "R1")) },
			"GET", "/v2/payments/refunds/R1", "", ""},
		{"eligible methods", func(c *paypal.Client) error { return discard(c.FindEligiblePaymentMethods(ctx(), nil)) },
			"POST", "/v2/payments/find-eligible-methods", "", `{}`},
	})
}

func TestAmountsFollowTheHandleCurrency(t *testing.T) {
	f := newFake(t, nil)
	jpy, err := newClient(t, f).WithCurrency("JPY")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := jpy.RefundCapturedPayment(ctx(), "C1", "", "1005", ""); err != nil {
		t.Fatal(err)
	}
	sameJSON(t, f.last(t).Body, `{"amount":{"currency_code":"JPY","value":"1005"}}`)

	if _, err := jpy.RefundCapturedPayment(ctx(), "C1", "", "1.5", ""); err != nil {
		t.Fatal(err)
	}
	sameJSON(t, f.last(t).Body, `{"amount":{"currency_code":"JPY","value":"2"}}`)

	before := len(f.api())
	if _, err := jpy.RefundCapturedPayment(ctx(), "C1", "", "12.3e1", ""); err == nil {
		t.Fatal("exponents are refused")
	}
	if _, err := jpy.RefundCapturedPayment(ctx(), "C1", "", "", ""); err == nil {
		t.Fatal("an empty amount is refused")
	}
	equal(t, len(f.api()), before) // no request for a bad amount
}

func TestSubscriptionsAPI(t *testing.T) {
	runEndpoints(t, []endpoint{
		{"create", func(c *paypal.Client) error {
			return discard(c.CreateSubscription(ctx(), paypal.Object{"plan_id": "P1"}))
		},
			"POST", "/v1/billing/subscriptions", "", `{"plan_id":"P1"}`},
		{"update", func(c *paypal.Client) error {
			return c.UpdateSubscription(ctx(), "S1", []paypal.Object{{"op": "replace", "path": "/x", "value": 1}})
		},
			"PATCH", "/v1/billing/subscriptions/S1", "", `[{"op":"replace","path":"/x","value":1}]`},
		{"show", func(c *paypal.Client) error {
			return discard(c.ShowSubscriptionDetails(ctx(), "S1", "last_failed_payment"))
		},
			"GET", "/v1/billing/subscriptions/S1", "fields=last_failed_payment", ""},
		{"activate", func(c *paypal.Client) error { return c.ActivateSubscription(ctx(), "S1", "back") },
			"POST", "/v1/billing/subscriptions/S1/activate", "", `{"reason":"back"}`},
		{"reactivate default reason", func(c *paypal.Client) error { return c.ReactivateSubscription(ctx(), "S1", "") },
			"POST", "/v1/billing/subscriptions/S1/activate", "", `{"reason":"Reactivating subscription"}`},
		{"cancel", func(c *paypal.Client) error { return c.CancelSubscription(ctx(), "S1", "no") },
			"POST", "/v1/billing/subscriptions/S1/cancel", "", `{"reason":"no"}`},
		{"suspend", func(c *paypal.Client) error { return c.SuspendSubscription(ctx(), "S1", "pause") },
			"POST", "/v1/billing/subscriptions/S1/suspend", "", `{"reason":"pause"}`},
		{"capture", func(c *paypal.Client) error { return discard(c.CaptureSubscriptionPayment(ctx(), "S1", "owed", "12")) },
			"POST", "/v1/billing/subscriptions/S1/capture", "", `{"note":"owed","capture_type":"OUTSTANDING_BALANCE","amount":{"currency_code":"USD","value":"12.00"}}`},
		{"revise", func(c *paypal.Client) error {
			return discard(c.ReviseSubscription(ctx(), "S1", paypal.Object{"plan_id": "P2"}))
		},
			"POST", "/v1/billing/subscriptions/S1/revise", "", `{"plan_id":"P2"}`},
		{"transactions", func(c *paypal.Client) error { return discard(c.ListSubscriptionTransactions(ctx(), "S1", t0, t1)) },
			"GET", "/v1/billing/subscriptions/S1/transactions", "start_time=2026-01-02T03%3A04%3A05Z&end_time=2026-01-09T10%3A00%3A00Z", ""},
		{"create plan", func(c *paypal.Client) error { return discard(c.CreatePlan(ctx(), paypal.Object{"name": "x"})) },
			"POST", "/v1/billing/plans", "", `{"name":"x"}`},
		{"list plans clamps the page size to 20", func(c *paypal.Client) error { return discard(c.WithPageSize(100).ListPlans(ctx())) },
			"GET", "/v1/billing/plans", "page=1&page_size=20&total_required=true", ""},
		{"list plans for product", func(c *paypal.Client) error {
			return discard(c.WithPage(3).WithTotals(false).ListPlansForProduct(ctx(), "PROD-1"))
		},
			"GET", "/v1/billing/plans", "page=3&page_size=20&total_required=false&product_id=PROD-1", ""},
		{"update plan", func(c *paypal.Client) error { return c.UpdatePlan(ctx(), "P1", []paypal.Object{}) },
			"PATCH", "/v1/billing/plans/P1", "", `[]`},
		{"show plan", func(c *paypal.Client) error { return discard(c.ShowPlanDetails(ctx(), "P1")) },
			"GET", "/v1/billing/plans/P1", "", ""},
		{"activate plan", func(c *paypal.Client) error { return c.ActivatePlan(ctx(), "P1") },
			"POST", "/v1/billing/plans/P1/activate", "", ""},
		{"deactivate plan", func(c *paypal.Client) error { return c.DeactivatePlan(ctx(), "P1") },
			"POST", "/v1/billing/plans/P1/deactivate", "", ""},
		{"update pricing", func(c *paypal.Client) error {
			return c.UpdatePlanPricing(ctx(), "P1", []paypal.Object{{"billing_cycle_sequence": 1}})
		}, "POST", "/v1/billing/plans/P1/update-pricing-schemes", "", `{"pricing_schemes":[{"billing_cycle_sequence":1}]}`},
		{"create product", func(c *paypal.Client) error { return discard(c.CreateProduct(ctx(), paypal.Object{"name": "p"})) },
			"POST", "/v1/catalogs/products", "", `{"name":"p"}`},
		{"list products", func(c *paypal.Client) error { return discard(c.WithPageSize(50).ListProducts(ctx())) },
			"GET", "/v1/catalogs/products", "page=1&page_size=50&total_required=true", ""},
		{"update product", func(c *paypal.Client) error { return c.UpdateProduct(ctx(), "PR1", []paypal.Object{}) },
			"PATCH", "/v1/catalogs/products/PR1", "", `[]`},
		{"show product", func(c *paypal.Client) error { return discard(c.ShowProductDetails(ctx(), "PR1")) },
			"GET", "/v1/catalogs/products/PR1", "", ""},
		{"agreement token", func(c *paypal.Client) error {
			return discard(c.CreateBillingAgreementToken(ctx(), paypal.Object{"a": 1}))
		},
			"POST", "/v1/billing-agreements/agreement-tokens", "", `{"a":1}`},
		{"agreement token details", func(c *paypal.Client) error { return discard(c.GetBillingAgreementTokenDetails(ctx(), "BA-T")) },
			"GET", "/v1/billing-agreements/agreement-tokens/BA-T", "", ""},
		{"create agreement", func(c *paypal.Client) error { return discard(c.CreateBillingAgreement(ctx(), "BA-T")) },
			"POST", "/v1/billing-agreements/agreements", "", `{"token_id":"BA-T"}`},
		{"update agreement", func(c *paypal.Client) error { return c.UpdateBillingAgreement(ctx(), "B1", []paypal.Object{}) },
			"PATCH", "/v1/billing-agreements/agreements/B1", "", `[]`},
		{"show agreement", func(c *paypal.Client) error { return discard(c.ShowBillingAgreementDetails(ctx(), "B1")) },
			"GET", "/v1/billing-agreements/agreements/B1", "", ""},
		{"cancel agreement", func(c *paypal.Client) error { return c.CancelBillingAgreement(ctx(), "B1") },
			"POST", "/v1/billing-agreements/agreements/B1/cancel", "", ""},
	})
}

func TestSubscriptionTransactionsDefaultToTheLastThirtyDays(t *testing.T) {
	f := newFake(t, nil)
	if _, err := newClient(t, f).ListSubscriptionTransactions(ctx(), "S1", time.Time{}, time.Time{}); err != nil {
		t.Fatal(err)
	}
	contains(t, f.last(t).Query, "start_time=")
	contains(t, f.last(t).Query, "end_time=")
}

func TestIsSubscriptionActive(t *testing.T) {
	status := "ACTIVE"
	f := newFake(t, func(int, rec) (int, string) { return 200, `{"id":"S1","status":"` + status + `"}` })
	client := newClient(t, f)
	active, err := client.IsSubscriptionActive(ctx(), "S1")
	if err != nil || !active {
		t.Fatalf("%v %v", active, err)
	}
	status = "SUSPENDED"
	if active, _ := client.IsSubscriptionActive(ctx(), "S1"); active {
		t.Fatal("suspended is not active")
	}
}

func TestWebhooksAPI(t *testing.T) {
	runEndpoints(t, []endpoint{
		{"create", func(c *paypal.Client) error {
			return discard(c.CreateWebhook(ctx(), "https://x.test/hook", "A.B", "C.D"))
		},
			"POST", "/v1/notifications/webhooks", "", `{"url":"https://x.test/hook","event_types":[{"name":"A.B"},{"name":"C.D"}]}`},
		{"list", func(c *paypal.Client) error { return discard(c.ListWebhooks(ctx())) },
			"GET", "/v1/notifications/webhooks", "", ""},
		{"delete", func(c *paypal.Client) error { return c.DeleteWebhook(ctx(), "W1") },
			"DELETE", "/v1/notifications/webhooks/W1", "", ""},
		{"update", func(c *paypal.Client) error { return discard(c.UpdateWebhook(ctx(), "W1", []paypal.Object{})) },
			"PATCH", "/v1/notifications/webhooks/W1", "", `[]`},
		{"show", func(c *paypal.Client) error { return discard(c.ShowWebhookDetails(ctx(), "W1")) },
			"GET", "/v1/notifications/webhooks/W1", "", ""},
		{"webhook events", func(c *paypal.Client) error { return discard(c.ListWebhookEvents(ctx(), "W1")) },
			"GET", "/v1/notifications/webhooks/W1/event-types", "", ""},
		{"event types", func(c *paypal.Client) error { return discard(c.ListEventTypes(ctx())) },
			"GET", "/v1/notifications/webhooks-event-types", "", ""},
		{"list events", func(c *paypal.Client) error {
			return discard(c.ListEvents(ctx(), paypal.Query{"page_size": "5", "event_type": "A.B"}))
		}, "GET", "/v1/notifications/webhooks-events", "event_type=A.B&page_size=5", ""},
		{"show event", func(c *paypal.Client) error { return discard(c.ShowEventDetails(ctx(), "E1")) },
			"GET", "/v1/notifications/webhooks-events/E1", "", ""},
		{"resend", func(c *paypal.Client) error { return discard(c.ResendEventNotification(ctx(), "E1", "W1")) },
			"POST", "/v1/notifications/webhooks-events/E1/resend", "", `{"webhook_ids":["W1"]}`},
		{"resend to all", func(c *paypal.Client) error { return discard(c.ResendEventNotification(ctx(), "E1")) },
			"POST", "/v1/notifications/webhooks-events/E1/resend", "", `{"webhook_ids":[]}`},
		{"simulate", func(c *paypal.Client) error { return discard(c.SimulateWebhookEvent(ctx(), "A.B", "W1", "", "1.0")) },
			"POST", "/v1/notifications/simulate-event", "", `{"event_type":"A.B","webhook_id":"W1","resource_version":"1.0"}`},
	})

	client := newClient(t, newFake(t, nil))
	if _, err := client.SimulateWebhookEvent(ctx(), "A.B", "", "", ""); err == nil {
		t.Fatal("a webhook id or URL is required")
	}
}

func TestVaultAPI(t *testing.T) {
	runEndpoints(t, []endpoint{
		{"create token", func(c *paypal.Client) error { return discard(c.CreatePaymentSourceToken(ctx(), paypal.Object{"a": 1})) },
			"POST", "/v3/vault/payment-tokens", "", `{"a":1}`},
		{"list tokens", func(c *paypal.Client) error { return discard(c.ListPaymentSourceTokens(ctx(), "CUST", 0, 5, true)) },
			"GET", "/v3/vault/payment-tokens", "customer_id=CUST&page=1&page_size=5&total_required=true", ""},
		{"show token", func(c *paypal.Client) error { return discard(c.ShowPaymentSourceTokenDetails(ctx(), "T1")) },
			"GET", "/v3/vault/payment-tokens/T1", "", ""},
		{"delete token", func(c *paypal.Client) error { return c.DeletePaymentSourceToken(ctx(), "T1") },
			"DELETE", "/v3/vault/payment-tokens/T1", "", ""},
		{"create setup token", func(c *paypal.Client) error { return discard(c.CreatePaymentSetupToken(ctx(), paypal.Object{"a": 1})) },
			"POST", "/v3/vault/setup-tokens", "", `{"a":1}`},
		{"show setup token", func(c *paypal.Client) error { return discard(c.ShowPaymentSetupTokenDetails(ctx(), "S1")) },
			"GET", "/v3/vault/setup-tokens/S1", "", ""},
		{"delete setup token", func(c *paypal.Client) error { return c.DeletePaymentSetupToken(ctx(), "S1") },
			"DELETE", "/v3/vault/setup-tokens/S1", "", ""},
		{"vault as setup token", func(c *paypal.Client) error {
			return discard(c.SendPaymentMethodRequest(ctx(), paypal.NewPaymentSource().PayPal(paypal.Object{"usage_type": "MERCHANT"}).CustomerID("C1").
				ExperienceContext(paypal.NewExperienceContext().BrandName("ignored")), true))
		}, "POST", "/v3/vault/setup-tokens", "", `{"payment_source":{"paypal":{"usage_type":"MERCHANT"}},"customer":{"id":"C1"}}`},
		{"vault as payment token", func(c *paypal.Client) error {
			return discard(c.SendPaymentMethodRequest(ctx(), paypal.NewPaymentSource().Token("ST-1", "SETUP_TOKEN"), false))
		}, "POST", "/v3/vault/payment-tokens", "", `{"payment_source":{"token":{"id":"ST-1","type":"SETUP_TOKEN"}}}`},
		{"list profiles", func(c *paypal.Client) error { return discard(c.ListWebExperienceProfiles(ctx())) },
			"GET", "/v1/payment-experience/web-profiles", "", ""},
		{"delete profile", func(c *paypal.Client) error { return c.DeleteWebExperienceProfile(ctx(), "XP-1") },
			"DELETE", "/v1/payment-experience/web-profiles/XP-1", "", ""},
		{"patch profile", func(c *paypal.Client) error { return c.PatchWebExperienceProfile(ctx(), "XP-1", []paypal.Object{}) },
			"PATCH", "/v1/payment-experience/web-profiles/XP-1", "", `[]`},
		{"update profile", func(c *paypal.Client) error {
			return c.UpdateWebExperienceProfile(ctx(), "XP-1", paypal.Object{"name": "n"})
		},
			"PUT", "/v1/payment-experience/web-profiles/XP-1", "", `{"name":"n"}`},
		{"show profile", func(c *paypal.Client) error { return discard(c.ShowWebExperienceProfileDetails(ctx(), "XP-1")) },
			"GET", "/v1/payment-experience/web-profiles/XP-1", "", ""},
	})

	f := newFake(t, nil)
	client := newClient(t, f)
	if _, err := client.ListPaymentSourceTokens(ctx(), "", 1, 1, false); err == nil {
		t.Fatal("a customer id is required")
	}
	if _, err := client.CreateWebExperienceProfile(ctx(), paypal.Object{"name": "n"}); err != nil {
		t.Fatal(err)
	}
	equal(t, len(f.last(t).Header.Get("PayPal-Request-Id")), 36)
	equal(t, f.last(t).Path, "/v1/payment-experience/web-profiles")
}

func TestTrackingPayoutsAPI(t *testing.T) {
	runEndpoints(t, []endpoint{
		{"batch tracking", func(c *paypal.Client) error {
			return discard(c.AddBatchTracking(ctx(), paypal.Object{"trackers": []any{}}))
		},
			"POST", "/v1/shipping/trackers-batch", "", `{"trackers":[]}`},
		{"add tracking", func(c *paypal.Client) error { return discard(c.AddTracking(ctx(), paypal.Object{"a": 1})) },
			"POST", "/v1/shipping/trackers", "", `{"a":1}`},
		{"list tracking", func(c *paypal.Client) error { return discard(c.ListTrackingDetails(ctx(), "TX", "1Z")) },
			"GET", "/v1/shipping/trackers", "transaction_id=TX&tracking_number=1Z", ""},
		{"list tracking without number", func(c *paypal.Client) error { return discard(c.ListTrackingDetails(ctx(), "TX", "")) },
			"GET", "/v1/shipping/trackers", "transaction_id=TX", ""},
		{"update tracking", func(c *paypal.Client) error {
			return c.UpdateTrackingDetails(ctx(), "TX-1Z", paypal.Object{"status": "SHIPPED"})
		},
			"PUT", "/v1/shipping/trackers/TX-1Z", "", `{"status":"SHIPPED"}`},
		{"show tracking", func(c *paypal.Client) error { return discard(c.ShowTrackingDetails(ctx(), "TX-1Z")) },
			"GET", "/v1/shipping/trackers/TX-1Z", "", ""},
		{"create payout", func(c *paypal.Client) error {
			return discard(c.CreateBatchPayout(ctx(), paypal.Object{"items": []any{}}))
		},
			"POST", "/v1/payments/payouts", "", `{"items":[]}`},
		{"show payout", func(c *paypal.Client) error { return discard(c.ShowBatchPayoutDetails(ctx(), "PB1", 2, 10, true)) },
			"GET", "/v1/payments/payouts/PB1", "page=2&page_size=10&total_required=true", ""},
		{"show payout plain", func(c *paypal.Client) error { return discard(c.ShowBatchPayoutDetails(ctx(), "PB1", 0, 0, false)) },
			"GET", "/v1/payments/payouts/PB1", "", ""},
		{"payout item", func(c *paypal.Client) error { return discard(c.ShowPayoutItemDetails(ctx(), "PI1")) },
			"GET", "/v1/payments/payouts-item/PI1", "", ""},
		{"cancel payout item", func(c *paypal.Client) error { return discard(c.CancelUnclaimedPayoutItem(ctx(), "PI1")) },
			"POST", "/v1/payments/payouts-item/PI1/cancel", "", ""},
		{"referenced payout", func(c *paypal.Client) error {
			return discard(c.CreateReferencedBatchPayout(ctx(), paypal.Object{"a": 1}))
		},
			"POST", "/v1/payments/referenced-payouts", "", `{"a":1}`},
		{"referenced items", func(c *paypal.Client) error { return discard(c.ListItemsReferencedInBatchPayout(ctx(), "RB1")) },
			"GET", "/v1/payments/referenced-payouts/RB1", "", ""},
		{"referenced item create", func(c *paypal.Client) error {
			return discard(c.CreateReferencedBatchPayoutItem(ctx(), paypal.Object{"a": 1}))
		},
			"POST", "/v1/payments/referenced-payouts-items", "", `{"a":1}`},
		{"referenced item show", func(c *paypal.Client) error { return discard(c.ShowReferencedPayoutItemDetails(ctx(), "RI1")) },
			"GET", "/v1/payments/referenced-payouts-items/RI1", "", ""},
	})
}

func TestReportingAPI(t *testing.T) {
	runEndpoints(t, []endpoint{
		{"transactions", func(c *paypal.Client) error {
			return discard(c.WithPage(2).WithPageSize(10).ListTransactions(ctx(), paypal.Query{"transaction_id": "TX"}, ""))
		}, "GET", "/v1/reporting/transactions", "transaction_id=TX&fields=all&page=2&page_size=10", ""},
		{"date range", func(c *paypal.Client) error {
			return discard(c.ListTransactionsForDateRange(ctx(), t0, t1, "transaction_info"))
		},
			"GET", "/v1/reporting/transactions", "end_date=2026-01-09T10%3A00%3A00Z&start_date=2026-01-02T03%3A04%3A05Z&fields=transaction_info&page=1&page_size=20", ""},
		{"by type", func(c *paypal.Client) error { return discard(c.ListTransactionsByType(ctx(), "T0006", t0, t1)) },
			"GET", "/v1/reporting/transactions", "end_date=2026-01-09T10%3A00%3A00Z&start_date=2026-01-02T03%3A04%3A05Z&transaction_type=T0006&fields=all&page=1&page_size=20", ""},
		{"by status", func(c *paypal.Client) error { return discard(c.ListTransactionsByStatus(ctx(), "S", t0, t1)) },
			"GET", "/v1/reporting/transactions", "end_date=2026-01-09T10%3A00%3A00Z&start_date=2026-01-02T03%3A04%3A05Z&transaction_status=S&fields=all&page=1&page_size=20", ""},
		{"balances", func(c *paypal.Client) error { return discard(c.ListBalances(ctx(), t0, "EUR")) },
			"GET", "/v1/reporting/balances", "currency_code=EUR&as_of_time=2026-01-02T03%3A04%3A05Z", ""},
		{"balances default currency", func(c *paypal.Client) error { return discard(c.ListBalances(ctx(), t1, "")) },
			"GET", "/v1/reporting/balances", "currency_code=USD&as_of_time=2026-01-09T10%3A00%3A00Z", ""},
	})
}

func TestGetTransactionDetails(t *testing.T) {
	f := newFake(t, func(int, rec) (int, string) {
		return 200, `{"transaction_details":[{"transaction_info":{"transaction_id":"TX1"}}]}`
	})
	client := newClient(t, f)
	details, err := client.GetTransactionDetails(ctx(), "TX1", 99)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := details["transaction_info"]; !ok {
		t.Fatalf("%v", details)
	}
	contains(t, f.last(t).Query, "transaction_id=TX1")

	empty := newFake(t, nil)
	none, err := newClient(t, empty).GetTransactionDetails(ctx(), "TX1", 0)
	if err != nil || none != nil {
		t.Fatalf("%v %v", none, err)
	}
}

func TestPartnerAndIdentityAPI(t *testing.T) {
	runEndpoints(t, []endpoint{
		{"referral", func(c *paypal.Client) error { return discard(c.CreatePartnerReferral(ctx(), paypal.Object{"a": 1})) },
			"POST", "/v2/customer/partner-referrals", "", `{"a":1}`},
		{"referral data", func(c *paypal.Client) error { return discard(c.ShowReferralData(ctx(), "PR1")) },
			"GET", "/v2/customer/partner-referrals/PR1", "", ""},
		{"seller tracking", func(c *paypal.Client) error { return discard(c.ListSellerTrackingInformation(ctx(), "PART", "TRK")) },
			"GET", "/v1/customer/partners/PART/merchant-integrations", "tracking_id=TRK", ""},
		{"seller status", func(c *paypal.Client) error { return discard(c.ShowSellerStatus(ctx(), "PART", "M1")) },
			"GET", "/v1/customer/partners/PART/merchant-integrations/M1", "", ""},
		{"merchant credentials", func(c *paypal.Client) error { return discard(c.ListMerchantCredentials(ctx(), "PART")) },
			"GET", "/v1/customer/partners/PART/merchant-integrations/credentials", "", ""},
		{"profile", func(c *paypal.Client) error { return discard(c.ShowProfileInfo(ctx())) },
			"GET", "/v1/identity/openidconnect/userinfo", "schema=openid", ""},
		{"users", func(c *paypal.Client) error { return discard(c.ListUsers(ctx(), "userName eq x", 1, 10)) },
			"GET", "/v2/scim/Users", "filter=userName%20eq%20x&startIndex=1&count=10", ""},
		{"user", func(c *paypal.Client) error { return discard(c.ShowUserDetails(ctx(), "U1")) },
			"GET", "/v2/scim/Users/U1", "", ""},
		{"delete user", func(c *paypal.Client) error { return c.DeleteUser(ctx(), "U1") },
			"DELETE", "/v2/scim/Users/U1", "", ""},
		{"application", func(c *paypal.Client) error {
			return discard(c.CreateMerchantApplication(ctx(), paypal.MerchantApplication{ClientName: "Acme", RedirectURIs: []string{"https://a.test/cb"}, Contacts: []string{"a@a.test"}}))
		}, "POST", "/v1/identity/applications", "", `{"application_type":"web","client_name":"Acme","redirect_uris":["https://a.test/cb"],"contacts":["a@a.test"]}`},
		{"account properties", func(c *paypal.Client) error {
			return discard(c.SetAccountProperties(ctx(), []paypal.Object{{"name": "f"}}, ""))
		},
			"POST", "/v1/identity/account-settings", "", `{"account_property":"BRAINTREE_MERCHANT","features":[{"name":"f"}]}`},
		{"disable account properties", func(c *paypal.Client) error { return discard(c.DisableAccountProperties(ctx(), "OTHER")) },
			"POST", "/v1/identity/account-settings/deactivate", "", `{"account_property":"OTHER"}`},
		{"client token", func(c *paypal.Client) error { return discard(c.GetClientToken(ctx())) },
			"POST", "/v1/identity/generate-token", "", ""},
	})
}

func TestIdentityContentTypes(t *testing.T) {
	f := newFake(t, nil)
	client := newClient(t, f)
	_, _ = client.ShowUserDetails(ctx(), "U1")
	equal(t, f.last(t).Header.Get("Content-Type"), "application/scim+json")
	_, _ = client.ShowProfileInfo(ctx())
	equal(t, f.last(t).Header.Get("Content-Type"), "application/x-www-form-urlencoded")
}

func TestFastlaneClientToken(t *testing.T) {
	f := newFake(t, func(int, rec) (int, string) { return 200, `{"client_token":"x"}` })
	client := newClient(t, f)
	// The oauth route answers a token-shaped body in the fake, so look at the request.
	_, err := client.GenerateFastlaneClientToken(ctx(), "a.test", "b.test")
	if err != nil {
		t.Fatal(err)
	}
	var req rec
	for _, r := range f.reqs {
		req = r
	}
	equal(t, req.Path, "/v1/oauth2/token")
	equal(t, string(req.Body), "grant_type=client_credentials&response_type=client_token&domains%5B%5D=a.test%2Cb.test")
	contains(t, req.Header.Get("Authorization"), "Basic ")
}
