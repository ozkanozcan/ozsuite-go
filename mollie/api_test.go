package mollie_test

import (
	"testing"

	"github.com/ozkanozcan/ozsuite-go/mollie"
)

type obj = map[string]any

func TestPaymentsCreateGetUpdateCancelAndEmbed(t *testing.T) {
	f := newFake(t).
		on("POST /v2/payments", 201, payment("tr_1", "open")).
		on("GET /v2/payments/tr_1", 200, payment("tr_1", "paid")).
		on("PATCH /v2/payments/tr_1", 200, payment("tr_1", "open")).
		on("DELETE /v2/payments/tr_1", 200, payment("tr_1", "canceled")).
		on("POST /v2/payments/tr_2/release-authorization", 202, nil)
	c := f.client(t)

	must(c.CreatePayment(ctx, mollie.CreatePayment{
		Amount: mollie.NewAmount("EUR", "10.00"), Description: "Order", RedirectURL: "https://shop.example/r",
		WebhookURL: "https://shop.example/hook", Method: []string{"ideal", "creditcard"}, Locale: "nl_NL",
		Metadata: obj{"order_id": 1}, Extra: obj{"captureDelay": "8 hours"},
	}))
	body := f.body(t, "POST /v2/payments")
	eq(t, body["webhookUrl"], any("https://shop.example/hook"))
	eq(t, body["captureDelay"], any("8 hours"))
	eq(t, len(body["method"].([]any)), 2)

	p := must(c.GetPaymentWith(ctx, "tr_1", mollie.NewQuery().Embed("refunds")))
	if !p.IsPaid() || p.Amount.Value != "10.00" || p.Metadata.(obj)["order_id"] != float64(12345) {
		t.Errorf("payment = %+v", p)
	}
	eq(t, f.last().Query, "embed=refunds")
	must(c.UpdatePayment(ctx, "tr_1", obj{"description": "New"}))
	eq(t, f.body(t, "PATCH /v2/payments/tr_1")["description"], any("New"))
	if !must(c.CancelPayment(ctx, "tr_1")).IsCanceled() {
		t.Error("cancel")
	}
	noErr(t, c.ReleaseAuthorization(ctx, "tr_2"))
}

func TestRecurringPaymentsUseTheCustomerAndSequenceType(t *testing.T) {
	f := newFake(t).on("POST /v2/payments", 201, payment("tr_9", "pending"))
	req := mollie.NewRecurringPayment(mollie.NewAmount("EUR", "5.00"), "Monthly", "cst_1")
	req.MandateID = "mdt_1"
	must(f.client(t).CreatePayment(ctx, req))
	body := f.body(t, "POST /v2/payments")
	eq(t, body["sequenceType"], any("recurring"))
	eq(t, body["customerId"], any("cst_1"))
	eq(t, body["mandateId"], any("mdt_1"))
	if _, set := body["redirectUrl"]; set {
		t.Error("no redirect for recurring")
	}
}

func TestPaymentHelpersReadRefundsAndStatus(t *testing.T) {
	body := payment("tr_1", "paid")
	body["amountRefunded"] = obj{"currency": "EUR", "value": "2.50"}
	body["isCancelable"] = false
	body["unknownFutureField"] = 1
	f := newFake(t).on("GET /v2/payments/tr_1", 200, body)
	p := must(f.client(t).GetPayment(ctx, "tr_1"))
	if !p.HasRefunds() || p.HasChargebacks() || p.IsRecurring() || p.IsCancelable == nil || *p.IsCancelable {
		t.Errorf("payment = %+v", p)
	}
	if !contains(string(p.Raw), "unknownFutureField") {
		t.Error("Raw must keep unknown fields")
	}
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && (len(sub) == 0 || indexOf(s, sub) >= 0)
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}

	return -1
}

func TestRefundsCreateGetListCancel(t *testing.T) {
	refund := obj{"resource": "refund", "id": "re_1", "status": "pending", "paymentId": "tr_1", "amount": obj{"currency": "EUR", "value": "2.00"}}
	f := newFake(t).
		on("POST /v2/payments/tr_1/refunds", 201, refund).
		on("GET /v2/payments/tr_1/refunds/re_1", 200, refund).
		on("GET /v2/payments/tr_1/refunds", 200, list("refunds", refund)).
		on("GET /v2/refunds", 200, list("refunds", refund)).
		on("DELETE /v2/payments/tr_1/refunds/re_1", 204, nil)
	c := f.client(t)

	eq(t, must(c.CreateRefund(ctx, "tr_1", mollie.CreateRefund{Amount: mollie.NewAmount("EUR", "2.00"), Description: "Return"})).ID, "re_1")
	eq(t, f.body(t, "POST /v2/payments/tr_1/refunds")["description"], any("Return"))
	eq(t, must(c.GetRefund(ctx, "tr_1", "re_1")).PaymentID, "tr_1")
	eq(t, len(must(c.ListRefunds(ctx, "tr_1", mollie.Query{})).Items), 1)
	eq(t, must(c.ListAllRefunds(ctx, mollie.Query{})).Count, 1)
	noErr(t, c.CancelRefund(ctx, "tr_1", "re_1"))
}

func TestCapturesAndChargebacks(t *testing.T) {
	capture := obj{"resource": "capture", "id": "cpt_1", "status": "succeeded", "paymentId": "tr_1"}
	cb := obj{"resource": "chargeback", "id": "chb_1", "paymentId": "tr_1"}
	f := newFake(t).
		on("POST /v2/payments/tr_1/captures", 201, capture).
		on("GET /v2/payments/tr_1/captures/cpt_1", 200, capture).
		on("GET /v2/payments/tr_1/captures", 200, list("captures", capture)).
		on("GET /v2/payments/tr_1/chargebacks/chb_1", 200, cb).
		on("GET /v2/payments/tr_1/chargebacks", 200, list("chargebacks", cb)).
		on("GET /v2/chargebacks", 200, list("chargebacks", cb))
	c := f.client(t)

	must(c.CreateCapture(ctx, "tr_1", mollie.CreateCapture{Amount: mollie.NewAmount("EUR", "5.00")}))
	eq(t, f.body(t, "POST /v2/payments/tr_1/captures")["amount"].(obj)["value"], any("5.00"))
	eq(t, must(c.GetCapture(ctx, "tr_1", "cpt_1")).Status, "succeeded")
	eq(t, must(c.ListCaptures(ctx, "tr_1", mollie.Query{})).Items[0].ID, "cpt_1")
	eq(t, must(c.GetChargeback(ctx, "tr_1", "chb_1")).ID, "chb_1")
	eq(t, must(c.ListChargebacks(ctx, "tr_1", mollie.Query{})).Count, 1)
	eq(t, must(c.ListAllChargebacks(ctx, mollie.Query{})).Count, 1)
}

func TestCustomersAndTheirPayments(t *testing.T) {
	cust := obj{"resource": "customer", "id": "cst_1", "name": "Ada", "email": "ada@example.com"}
	f := newFake(t).
		on("POST /v2/customers", 201, cust).
		on("GET /v2/customers/cst_1", 200, cust).
		on("GET /v2/customers", 200, list("customers", cust)).
		on("PATCH /v2/customers/cst_1", 200, cust).
		on("DELETE /v2/customers/cst_1", 204, nil).
		on("POST /v2/customers/cst_1/payments", 201, payment("tr_3", "open")).
		on("GET /v2/customers/cst_1/payments", 200, list("payments", payment("tr_3", "open")))
	c := f.client(t)

	eq(t, must(c.CreateCustomer(ctx, mollie.CreateCustomer{Name: "Ada", Email: "ada@example.com", Locale: "en_US"})).Email, "ada@example.com")
	eq(t, f.body(t, "POST /v2/customers")["locale"], any("en_US"))
	must(c.GetCustomer(ctx, "cst_1"))
	eq(t, must(c.ListCustomers(ctx, mollie.Query{})).Count, 1)
	must(c.UpdateCustomer(ctx, "cst_1", obj{"name": "Ada L."}))
	noErr(t, c.DeleteCustomer(ctx, "cst_1"))
	must(c.CreateCustomerPayment(ctx, "cst_1", mollie.CreatePayment{SequenceType: "first", Amount: mollie.NewAmount("EUR", "0.01")}))
	eq(t, f.body(t, "POST /v2/customers/cst_1/payments")["sequenceType"], any("first"))
	eq(t, must(c.ListCustomerPayments(ctx, "cst_1", mollie.Query{})).Count, 1)
}

func TestMandatesCreateGetListRevoke(t *testing.T) {
	m := obj{"resource": "mandate", "id": "mdt_1", "status": "valid", "method": "directdebit"}
	f := newFake(t).
		on("POST /v2/customers/cst_1/mandates", 201, m).
		on("GET /v2/customers/cst_1/mandates/mdt_1", 200, m).
		on("GET /v2/customers/cst_1/mandates", 200, list("mandates", m)).
		on("DELETE /v2/customers/cst_1/mandates/mdt_1", 204, nil)
	c := f.client(t)

	req := mollie.NewDirectDebitMandate("Ada", "NL55INGB0000000000")
	req.SignatureDate = "2026-12-01"
	eq(t, must(c.CreateMandate(ctx, "cst_1", req)).Status, "valid")
	body := f.body(t, "POST /v2/customers/cst_1/mandates")
	eq(t, body["method"], any("directdebit"))
	eq(t, body["consumerAccount"], any("NL55INGB0000000000"))
	must(c.GetMandate(ctx, "cst_1", "mdt_1"))
	eq(t, must(c.ListMandates(ctx, "cst_1", mollie.Query{})).Count, 1)
	noErr(t, c.RevokeMandate(ctx, "cst_1", "mdt_1"))
}

func TestSubscriptionsCoverTheWholeLifecycle(t *testing.T) {
	sub := obj{"resource": "subscription", "id": "sub_1", "status": "active", "interval": "1 month", "times": 12, "timesRemaining": 11}
	f := newFake(t).
		on("POST /v2/customers/cst_1/subscriptions", 201, sub).
		on("GET /v2/customers/cst_1/subscriptions/sub_1", 200, sub).
		on("GET /v2/customers/cst_1/subscriptions", 200, list("subscriptions", sub)).
		on("GET /v2/subscriptions", 200, list("subscriptions", sub)).
		on("PATCH /v2/customers/cst_1/subscriptions/sub_1", 200, sub).
		on("DELETE /v2/customers/cst_1/subscriptions/sub_1", 200, obj{"id": "sub_1", "status": "canceled"}).
		on("GET /v2/customers/cst_1/subscriptions/sub_1/payments", 200, list("payments", payment("tr_5", "paid")))
	c := f.client(t)

	times := 12
	got := must(c.CreateSubscription(ctx, "cst_1", mollie.CreateSubscription{
		Amount: mollie.NewAmount("EUR", "9.99"), Interval: "1 month", Description: "Gold", Times: &times, WebhookURL: "https://shop.example/hook",
	}))
	if got.TimesRemaining == nil || *got.TimesRemaining != 11 {
		t.Error("timesRemaining")
	}
	body := f.body(t, "POST /v2/customers/cst_1/subscriptions")
	eq(t, body["times"], any(float64(12)))
	eq(t, body["interval"], any("1 month"))
	must(c.GetSubscription(ctx, "cst_1", "sub_1"))
	eq(t, must(c.ListSubscriptions(ctx, "cst_1", mollie.Query{})).Count, 1)
	eq(t, must(c.ListAllSubscriptions(ctx, mollie.Query{})).Count, 1)
	must(c.UpdateSubscription(ctx, "cst_1", "sub_1", obj{"times": 6}))
	eq(t, must(c.CancelSubscription(ctx, "cst_1", "sub_1")).Status, "canceled")
	if !must(c.ListSubscriptionPayments(ctx, "cst_1", "sub_1", mollie.Query{})).Items[0].IsPaid() {
		t.Error("payments")
	}
}

func TestOrdersAndShipments(t *testing.T) {
	order := obj{"resource": "order", "id": "ord_1", "status": "created", "orderNumber": "1001", "lines": []any{obj{"id": "odl_1"}}}
	ship := obj{"resource": "shipment", "id": "shp_1", "orderId": "ord_1"}
	f := newFake(t).
		on("POST /v2/orders", 201, order).on("GET /v2/orders/ord_1", 200, order).on("GET /v2/orders", 200, list("orders", order)).
		on("PATCH /v2/orders/ord_1", 200, order).on("DELETE /v2/orders/ord_1", 200, order).
		on("PATCH /v2/orders/ord_1/lines/odl_1", 200, order).on("DELETE /v2/orders/ord_1/lines", 204, nil).
		on("POST /v2/orders/ord_1/payments", 201, payment("tr_7", "open")).
		on("POST /v2/orders/ord_1/refunds", 201, obj{"id": "re_9"}).on("GET /v2/orders/ord_1/refunds", 200, list("refunds", obj{"id": "re_9"})).
		on("POST /v2/orders/ord_1/shipments", 201, ship).on("GET /v2/orders/ord_1/shipments/shp_1", 200, ship).
		on("GET /v2/orders/ord_1/shipments", 200, list("shipments", ship)).on("PATCH /v2/orders/ord_1/shipments/shp_1", 200, ship)
	c := f.client(t)

	eq(t, len(must(c.CreateOrder(ctx, obj{"orderNumber": "1001"})).Lines), 1)
	eq(t, must(c.GetOrder(ctx, "ord_1", mollie.NewQuery().Embed("payments"))).OrderNumber, "1001")
	eq(t, must(c.ListOrders(ctx, mollie.Query{})).Count, 1)
	must(c.UpdateOrder(ctx, "ord_1", obj{}))
	must(c.CancelOrder(ctx, "ord_1"))
	must(c.UpdateOrderLine(ctx, "ord_1", "odl_1", obj{"quantity": 2}))
	noErr(t, c.CancelOrderLines(ctx, "ord_1", obj{"lines": []any{obj{"id": "odl_1"}}}))
	eq(t, f.body(t, "DELETE /v2/orders/ord_1/lines")["lines"].([]any)[0].(obj)["id"], any("odl_1"))
	must(c.CreateOrderPayment(ctx, "ord_1", obj{"method": "ideal"}))
	must(c.CreateOrderRefund(ctx, "ord_1", obj{"lines": []any{}}))
	eq(t, must(c.ListOrderRefunds(ctx, "ord_1", mollie.Query{})).Count, 1)
	eq(t, must(c.CreateShipment(ctx, "ord_1", obj{})).ID, "shp_1")
	must(c.GetShipment(ctx, "ord_1", "shp_1"))
	eq(t, must(c.ListShipments(ctx, "ord_1", mollie.Query{})).Count, 1)
	must(c.UpdateShipment(ctx, "ord_1", "shp_1", obj{"tracking": obj{}}))
}

func TestMethodsSettlementsAndBalances(t *testing.T) {
	method := obj{"resource": "method", "id": "ideal", "description": "iDEAL", "minimumAmount": obj{"currency": "EUR", "value": "0.01"}}
	stl := obj{"resource": "settlement", "id": "stl_1", "status": "paidout"}
	bal := obj{"resource": "balance", "id": "bal_1", "currency": "EUR"}
	f := newFake(t).
		on("GET /v2/methods", 200, list("methods", method)).on("GET /v2/methods/all", 200, list("methods", method)).on("GET /v2/methods/ideal", 200, method).
		on("GET /v2/settlements", 200, list("settlements", stl)).on("GET /v2/settlements/stl_1", 200, stl).
		on("GET /v2/settlements/open", 200, stl).on("GET /v2/settlements/next", 200, stl).
		on("GET /v2/balances", 200, list("balances", bal)).on("GET /v2/balances/bal_1", 200, bal).on("GET /v2/balances/primary", 200, bal).
		on("GET /v2/balances/bal_1/report", 200, obj{"resource": "balance-report", "grouping": "status-balances"}).
		on("GET /v2/balances/bal_1/transactions", 200, list("balance_transactions", obj{"id": "baltr_1"}))
	for _, kind := range []string{"payments", "refunds", "chargebacks", "captures"} {
		f.on("GET /v2/settlements/stl_1/"+kind, 200, list(kind, obj{"id": "x_1"}))
	}
	c := f.client(t)

	q := mollie.NewQuery().With("amount[value]", "10.00").With("amount[currency]", "EUR").With("include", "issuers")
	eq(t, must(c.ListMethods(ctx, q)).Items[0].ID, "ideal")
	eq(t, f.last().Query, "amount%5Bvalue%5D=10.00&amount%5Bcurrency%5D=EUR&include=issuers")
	eq(t, must(c.ListAllMethods(ctx, mollie.Query{})).Count, 1)
	eq(t, must(c.GetMethod(ctx, "ideal", mollie.Query{})).MinimumAmount.Value, "0.01")

	eq(t, must(c.ListSettlements(ctx, mollie.Query{})).Count, 1)
	eq(t, must(c.GetSettlement(ctx, "stl_1")).Status, "paidout")
	must(c.GetOpenSettlement(ctx))
	must(c.GetNextSettlement(ctx))
	eq(t, must(c.ListSettlementPayments(ctx, "stl_1", mollie.Query{})).Count, 1)
	eq(t, must(c.ListSettlementRefunds(ctx, "stl_1", mollie.Query{})).Count, 1)
	eq(t, must(c.ListSettlementChargebacks(ctx, "stl_1", mollie.Query{})).Count, 1)
	eq(t, must(c.ListSettlementCaptures(ctx, "stl_1", mollie.Query{})).Count, 1)

	eq(t, must(c.ListBalances(ctx, mollie.Query{})).Count, 1)
	eq(t, must(c.GetBalance(ctx, "bal_1")).Currency, "EUR")
	must(c.GetPrimaryBalance(ctx))
	eq(t, must(c.GetBalanceReport(ctx, "bal_1", mollie.NewQuery().With("from", "2026-12-01")))["grouping"], any("status-balances"))
	eq(t, must(c.ListBalanceTransactions(ctx, "bal_1", mollie.Query{})).Items[0]["id"], any("baltr_1"))
}

func TestProfilesOrganizationsAndPermissions(t *testing.T) {
	profile := obj{"resource": "profile", "id": "pfl_1", "name": "Shop"}
	f := newFake(t).
		on("POST /v2/profiles", 201, profile).on("GET /v2/profiles/pfl_1", 200, profile).on("GET /v2/profiles/me", 200, profile).
		on("GET /v2/profiles", 200, list("profiles", profile)).on("PATCH /v2/profiles/pfl_1", 200, profile).on("DELETE /v2/profiles/pfl_1", 204, nil).
		on("POST /v2/profiles/pfl_1/methods/ideal", 201, obj{"id": "ideal"}).on("DELETE /v2/profiles/pfl_1/methods/ideal", 204, nil).
		on("GET /v2/organizations/me", 200, obj{"resource": "organization", "id": "org_1", "name": "Acme", "email": "a@acme.test"}).
		on("GET /v2/organizations/org_1", 200, obj{"id": "org_1", "name": "Acme"}).
		on("GET /v2/permissions", 200, list("permissions", obj{"id": "payments.read", "granted": true}, obj{"id": "webhooks.write", "granted": false})).
		on("GET /v2/permissions/payments.read", 200, obj{"id": "payments.read", "granted": true})
	c := f.client(t)

	eq(t, must(c.CreateProfile(ctx, obj{"name": "Shop"})).ID, "pfl_1")
	eq(t, must(c.GetProfile(ctx, "pfl_1")).Name, "Shop")
	must(c.GetCurrentProfile(ctx))
	eq(t, must(c.ListProfiles(ctx, mollie.Query{})).Count, 1)
	must(c.UpdateProfile(ctx, "pfl_1", obj{"name": "Shop 2"}))
	noErr(t, c.DeleteProfile(ctx, "pfl_1"))
	eq(t, must(c.EnableMethod(ctx, "pfl_1", "ideal")).ID, "ideal")
	noErr(t, c.DisableMethod(ctx, "pfl_1", "ideal"))

	eq(t, must(c.GetCurrentOrganization(ctx)).Email, "a@acme.test")
	eq(t, must(c.GetOrganization(ctx, "org_1")).Name, "Acme")
	eq(t, must(c.HasPermission(ctx, "payments.read")), true)
	eq(t, must(c.HasPermission(ctx, "webhooks.write")), false)
	eq(t, must(c.GetPermission(ctx, "payments.read")).Granted, true)
}

func TestPaymentLinksAndTerminals(t *testing.T) {
	link := obj{"resource": "payment-link", "id": "pl_1", "description": "Invoice 7", "_links": obj{"paymentLink": obj{"href": "https://payment-links.mollie.com/payment/abc"}}}
	f := newFake(t).
		on("POST /v2/payment-links", 201, link).on("GET /v2/payment-links/pl_1", 200, link).on("GET /v2/payment-links", 200, list("payment_links", link)).
		on("PATCH /v2/payment-links/pl_1", 200, link).on("DELETE /v2/payment-links/pl_1", 204, nil).
		on("GET /v2/payment-links/pl_1/payments", 200, list("payments", payment("tr_8", "paid"))).
		on("GET /v2/terminals", 200, list("terminals", obj{"id": "term_1", "status": "active"})).on("GET /v2/terminals/term_1", 200, obj{"id": "term_1", "brand": "PAX"})
	c := f.client(t)

	made := must(c.CreatePaymentLink(ctx, mollie.CreatePaymentLink{Description: "Invoice 7", Amount: mollie.NewAmount("EUR", "7.00"), RedirectURL: "https://shop.example/thanks"}))
	eq(t, made.PaymentURL(), "https://payment-links.mollie.com/payment/abc")
	eq(t, made.IsPaid(), false)
	eq(t, f.body(t, "POST /v2/payment-links")["redirectUrl"], any("https://shop.example/thanks"))
	must(c.GetPaymentLink(ctx, "pl_1"))
	eq(t, must(c.ListPaymentLinks(ctx, mollie.Query{})).Count, 1)
	must(c.UpdatePaymentLink(ctx, "pl_1", obj{"archived": true}))
	noErr(t, c.DeletePaymentLink(ctx, "pl_1"))
	eq(t, must(c.ListPaymentLinkPayments(ctx, "pl_1", mollie.Query{})).Items[0].IsPaid(), true)
	eq(t, must(c.ListTerminals(ctx, mollie.Query{})).Items[0].Status, "active")
	eq(t, must(c.GetTerminal(ctx, "term_1")).Brand, "PAX")
}

func TestTheWebhooksAPIReturnsTheSecretOnceAndNeverPrintsIt(t *testing.T) {
	hook := obj{"resource": "webhook", "id": "hook_1", "name": "Shop", "eventTypes": []string{"payment.paid"}, "status": "enabled", "webhookSecret": "whsec_supersecret"}
	f := newFake(t).
		on("POST /v2/webhooks", 201, hook).on("GET /v2/webhooks/hook_1", 200, hook).on("GET /v2/webhooks", 200, list("webhooks", hook)).
		on("PATCH /v2/webhooks/hook_1", 200, hook).on("DELETE /v2/webhooks/hook_1", 204, nil).on("POST /v2/webhooks/hook_1/ping", 202, nil)
	c := f.client(t)

	made := must(c.CreateWebhook(ctx, mollie.CreateWebhook{Name: "Shop", URL: "https://shop.example/hook", EventTypes: []string{"payment.paid"}, Testmode: ptr(true)}))
	eq(t, made.WebhookSecret, "whsec_supersecret")
	for _, text := range []string{made.String(), jsonOfPrint(made), jsonOfPrint(*made)} {
		if contains(text, "whsec_supersecret") {
			t.Errorf("secret printed: %s", text)
		}
	}
	body := f.body(t, "POST /v2/webhooks")
	eq(t, body["testmode"], any(true))
	eq(t, body["eventTypes"].([]any)[0], any("payment.paid"))
	must(c.GetWebhook(ctx, "hook_1"))
	eq(t, must(c.ListWebhooks(ctx, mollie.Query{})).Count, 1)
	must(c.UpdateWebhook(ctx, "hook_1", obj{"name": "New"}))
	noErr(t, c.TestWebhook(ctx, "hook_1"))
	noErr(t, c.DeleteWebhook(ctx, "hook_1"))
}
