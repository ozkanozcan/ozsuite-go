package paypal_test

import (
	"errors"
	"math/big"
	"testing"
	"time"

	"github.com/ozkanozcan/ozsuite-go/paypal"
)

func TestAmountFormatting(t *testing.T) {
	cases := []struct{ in, cur, want string }{
		{"10.5", "USD", "10.50"},
		{"10", "USD", "10.00"},
		{"0.005", "USD", "0.01"},   // half away from zero
		{"-0.005", "USD", "-0.01"}, // and for negatives
		{"-0.001", "USD", "0.00"},
		{"1005", "JPY", "1005"},
		{"1.5", "JPY", "2"},
		{"0.4", "HUF", "0"},
		{"99.999", "twd", "100"},
		{" 7.1 ", "EUR", "7.10"},
		{".5", "USD", "0.50"},
		{"+3", "USD", "3.00"},
		{"123456789012345678901234567890.125", "USD", "123456789012345678901234567890.13"},
	}
	for _, tc := range cases {
		got, err := paypal.FormatAmount(tc.in, tc.cur)
		if err != nil || got != tc.want {
			t.Errorf("FormatAmount(%q, %s) = %q, %v; want %q", tc.in, tc.cur, got, err, tc.want)
		}
	}
	for _, bad := range []string{"", "abc", "1e3", "1/2", "1,5", "--1", "1.2.3", "NaN", "0x10"} {
		if _, err := paypal.FormatAmount(bad, "USD"); !errors.Is(err, paypal.ErrInvalidArgument) {
			t.Errorf("%q: %v", bad, err)
		}
	}
	equal(t, paypal.Decimals("jpy"), 0)
	equal(t, paypal.Decimals("USD"), 2)
}

func TestMoney(t *testing.T) {
	m, err := paypal.NewMoney("10.5", "usd")
	if err != nil {
		t.Fatal(err)
	}
	equal(t, mustJSON(t, m), `{"currency_code":"USD","value":"10.50"}`)
	equal(t, m.String(), "10.50 USD")
	equal(t, paypal.MoneyFromMinor(1999, "eur").Value, "19.99")
	equal(t, paypal.MoneyFromMinor(5, "USD").Value, "0.05")
	equal(t, paypal.MoneyFromMinor(-250, "USD").Value, "-2.50")
	equal(t, paypal.MoneyFromMinor(1005, "JPY").Value, "1005")
	rat, err := paypal.Money{Value: "19.99"}.Rat()
	if err != nil || rat.Cmp(big.NewRat(1999, 100)) != 0 {
		t.Fatalf("%v %v", rat, err)
	}
	if _, err := (paypal.Money{Value: "x"}).Rat(); !errors.Is(err, paypal.ErrDecode) {
		t.Fatal(err)
	}
	if _, err := paypal.NewMoney("nope", "USD"); err == nil {
		t.Fatal("want an error")
	}
	for in, want := range map[string]string{"8.875": "8.875", "19": "19.00", "7.5": "7.50", "0.1234567": "0.123457", "10.000000": "10.00"} {
		got, err := paypal.FormatPercentage(in)
		if err != nil || got != want {
			t.Errorf("%s: %q %v", in, got, err)
		}
	}
}

func TestExperienceContextIsFilteredPerPaymentMethod(t *testing.T) {
	ctxt := func() *paypal.ExperienceContext {
		return paypal.NewExperienceContext().BrandName("Acme").Locale("en-US").ShippingPreference("NO_SHIPPING").
			UserAction("PAY_NOW").LandingPage("LOGIN").PaymentMethodPreference("UNRESTRICTED").
			ReturnAndCancelURL("https://a.test/ok", "https://a.test/no").Set("consumer_ip", "1.2.3.4")
	}
	keys := func(o paypal.Object) []string {
		out := []string{}
		for k := range o {
			out = append(out, k)
		}

		return out
	}
	equal(t, len(ctxt().ForMethod("paypal")), 8)
	equal(t, len(ctxt().ForMethod("venmo")), 3)
	equal(t, len(ctxt().ForMethod("card")), 2)
	equal(t, len(ctxt().ForMethod("token")), 0)
	equal(t, len(ctxt().ForMethod("blik")), 6)
	equal(t, len(ctxt().ForMethod("ideal")), 5)
	equal(t, len(ctxt().ForMethod("crypto")), 3)
	equal(t, len(ctxt().ForMethod("unknown_method")), len(keys(ctxt().Fields())))
	equal(t, len(ctxt().ForSubscription()), 6)
	if ctxt().IsEmpty() || !paypal.NewExperienceContext().IsEmpty() {
		t.Fatal("IsEmpty")
	}

	cb := paypal.NewExperienceContext().ShippingAddressChangeCallback("https://a.test/cb", "SHIPPING_ADDRESS", "SHIPPING_ADDRESS", "SHIPPING_OPTIONS")
	if err := cb.Err(); err != nil {
		t.Fatal(err)
	}
	sameJSON(t, []byte(mustJSON(t, cb.Fields())), `{"order_update_callback_config":{"callback_url":"https://a.test/cb","callback_events":["SHIPPING_ADDRESS","SHIPPING_OPTIONS"]}}`)
	for _, events := range [][]string{nil, {"BOGUS"}} {
		bad := paypal.NewExperienceContext().ShippingAddressChangeCallback("u", events...)
		if !errors.Is(bad.Err(), paypal.ErrInvalidArgument) {
			t.Fatalf("%v", events)
		}
		if _, err := paypal.NewPaymentSource().PayPal(nil).ExperienceContext(bad).Build(); err == nil {
			t.Fatal("Build reports the experience error")
		}
	}
}

func TestPaymentSourceBuild(t *testing.T) {
	// Defaults to a paypal source when only context or a stored credential is set.
	built, err := paypal.NewPaymentSource().
		ExperienceContext(paypal.NewExperienceContext().BrandName("Acme").Set("junk", 1)).
		StoredCredential(paypal.NewStoredCredential("MERCHANT", "RECURRING", "SUBSEQUENT").Usage("SUBSEQUENT")).Build()
	if err != nil {
		t.Fatal(err)
	}
	sameJSON(t, []byte(mustJSON(t, built)), `{"paypal":{"experience_context":{"brand_name":"Acme"},"stored_credential":{"payment_initiator":"MERCHANT","usage_pattern":"SUBSEQUENT","usage":"SUBSEQUENT"}}}`)

	// For a card the stored credential keeps payment_type and the previous transaction.
	built, _ = paypal.NewPaymentSource().Card(paypal.Object{"number": "4111"}).
		CardBillingAddress("1 Main St", "Town", "CA", "90210", "US", "").
		CardVerification("SCA_ALWAYS").CardVaulting("ON_SUCCESS").
		ExperienceContext(paypal.NewExperienceContext().BrandName("x").ReturnAndCancelURL("r", "c")).
		StoredCredential(paypal.NewStoredCredential("MERCHANT", "RECURRING", "SUBSEQUENT").PreviousTransaction("TX1", "0126", "", "VISA")).Build()
	sameJSON(t, []byte(mustJSON(t, built)), `{"card":{"number":"4111",
		"billing_address":{"address_line_1":"1 Main St","admin_area_2":"Town","admin_area_1":"CA","postal_code":"90210","country_code":"US"},
		"attributes":{"verification":{"method":"SCA_ALWAYS"},"vault":{"store_in_vault":"ON_SUCCESS"}},
		"experience_context":{"return_url":"r","cancel_url":"c"},
		"stored_credential":{"payment_initiator":"MERCHANT","payment_type":"RECURRING","previous_network_transaction_reference":{"id":"TX1","date":"0126","network":"VISA"}}}}`)

	// A token source accepts no experience context and no stored credential.
	built, _ = paypal.NewPaymentSource().Token("T1", "PAYMENT_METHOD_TOKEN").
		ExperienceContext(paypal.NewExperienceContext().BrandName("x")).
		StoredCredential(paypal.NewStoredCredential("MERCHANT", "RECURRING", "SUBSEQUENT")).Build()
	sameJSON(t, []byte(mustJSON(t, built)), `{"token":{"id":"T1","type":"PAYMENT_METHOD_TOKEN"}}`)

	// Method replaces earlier details, Build does not change the source, IsEmpty and Raw.
	src := paypal.NewPaymentSource().PayPal(paypal.Object{"a": 1}).PayPal(paypal.Object{"b": 2}).
		ExperienceContext(paypal.NewExperienceContext().BrandName("x")).CustomerID("C1")
	_, _ = src.Build()
	sameJSON(t, []byte(mustJSON(t, src.Raw())), `{"paypal":{"b":2}}`)
	equal(t, src.GetCustomerID(), "C1")
	if src.IsEmpty() || !paypal.NewPaymentSource().IsEmpty() {
		t.Fatal("IsEmpty")
	}
	for _, name := range []string{"venmo", "apple_pay", "google_pay", "pay_upon_invoice"} {
		_ = name
	}
	all := paypal.NewPaymentSource().Venmo(nil).ApplePay(nil).GooglePay(nil).PayUponInvoice(nil)
	equal(t, len(all.Raw()), 4)
	if paypal.NewStoredCredential("a", "b", "c").ForMethod("ideal") != nil {
		t.Fatal("no stored credential for ideal")
	}
}

func TestBillingPlanBuilder(t *testing.T) {
	body, err := paypal.NewBillingPlanBuilder().ForProduct("PROD-1").Named("Pro", "Pro plan").
		Monthly("9.99", 0).TrialMonthly("0", 1).WithSetupFee("5", "CANCEL_SUBSCRIPTION").WithTax("8.875", false).
		WithFailureThreshold(2).Build()
	if err != nil {
		t.Fatal(err)
	}
	sameJSON(t, []byte(mustJSON(t, body)), `{
		"product_id":"PROD-1","name":"Pro","description":"Pro plan","status":"ACTIVE",
		"billing_cycles":[
			{"frequency":{"interval_unit":"MONTH","interval_count":1},"tenure_type":"TRIAL","sequence":1,"total_cycles":1,"pricing_scheme":{"fixed_price":{"value":"0.00","currency_code":"USD"}}},
			{"frequency":{"interval_unit":"MONTH","interval_count":1},"tenure_type":"REGULAR","sequence":2,"total_cycles":0,"pricing_scheme":{"fixed_price":{"value":"9.99","currency_code":"USD"}}}],
		"payment_preferences":{"auto_bill_outstanding":true,"setup_fee_failure_action":"CANCEL","payment_failure_threshold":2,"setup_fee":{"value":"5.00","currency_code":"USD"}},
		"taxes":{"percentage":"8.875","inclusive":false}}`)

	jpy, _ := paypal.NewBillingPlanBuilder().WithCurrency("jpy").Annual("12000", 5).TrialDaily("0", 7).TrialWeekly("1", 1).TrialAnnual("1", 1).Daily("1", 1).Weekly("1", 1).
		RegularCycle("year", 2, "1", 1).Build()
	cycles := jpy["billing_cycles"].([]paypal.Object)
	equal(t, len(cycles), 7)
	equal(t, cycles[0]["tenure_type"].(string), "TRIAL")
	equal(t, cycles[3]["sequence"].(int), 4)
	equal(t, cycles[3]["tenure_type"].(string), "REGULAR")
	equal(t, cycles[3]["pricing_scheme"].(paypal.Object)["fixed_price"].(paypal.Object)["value"].(string), "12000")

	for name, b := range map[string]*paypal.BillingPlanBuilder{
		"interval":       paypal.NewBillingPlanBuilder().Monthly("1", 1).RegularCycle("DECADE", 1, "1", 1),
		"price":          paypal.NewBillingPlanBuilder().Monthly("one", 1),
		"failure action": paypal.NewBillingPlanBuilder().WithSetupFee("1", "EXPLODE"),
		"fee":            paypal.NewBillingPlanBuilder().WithSetupFee("x", "CONTINUE"),
		"tax":            paypal.NewBillingPlanBuilder().WithTax("x", true),
	} {
		if _, err := b.Build(); !errors.Is(err, paypal.ErrInvalidArgument) {
			t.Fatalf("%s: %v", name, err)
		}
	}

	f := newFake(t, func(int, rec) (int, string) { return 201, `{"id":"P-1"}` })
	plan, err := paypal.NewBillingPlanBuilder().ForProduct("PROD-1").Named("n", "").Monthly("1", 0).Create(ctx(), newClient(t, f))
	if err != nil || plan["id"] != "P-1" {
		t.Fatalf("%v %v", plan, err)
	}
	equal(t, f.last(t).Path, "/v1/billing/plans")
	if _, err := paypal.NewBillingPlanBuilder().Monthly("x", 1).Create(ctx(), newClient(t, f)); err == nil {
		t.Fatal("want an error")
	}
}

func TestSubscriptionBuilderSetsUpProductPlanAndSubscription(t *testing.T) {
	f := newFake(t, func(n int, r rec) (int, string) {
		switch r.Path {
		case "/v1/catalogs/products":
			return 201, `{"id":"PROD-NEW"}`
		case "/v1/billing/plans":
			return 201, `{"id":"P-NEW"}`
		default:
			return 201, `{"id":"I-SUB","status":"APPROVAL_PENDING","links":[{"href":"https://pp/approve","rel":"approve"}]}`
		}
	})
	client := newClient(t, f)
	start := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)

	setup, err := paypal.NewSubscriptionBuilder().
		AddProduct("Demo Product", "A demo", "SERVICE", "SOFTWARE").AddProduct("ignored", "", "", "").
		AddPlanTrialPricing("day", 7, "0", 1).
		AddMonthlyPlan("Demo Plan", "A plan", "30", 0).AddAnnualPlan("ignored", "", "1", 0).
		AddSetupFee("9.99").AddTaxes("19", true).AddCustomID("cust-1").AddPaymentFailureThreshold(5).
		AddShippingAddress("John Doe", "1 Main St", "", "Town", "CA", "90210", "US").
		ExperienceContext(paypal.NewExperienceContext().BrandName("Acme").ReturnAndCancelURL("r", "c").Set("junk", 1)).
		SetupSubscription(ctx(), client, "John", "john@x.test", start)
	if err != nil {
		t.Fatal(err)
	}
	equal(t, setup.ApproveLink(), "https://pp/approve")
	equal(t, setup.BillingPlanID, "P-NEW")
	equal(t, setup.ProductID, "PROD-NEW")

	reqs := f.api()
	equal(t, len(reqs), 3)
	sameJSON(t, reqs[0].Body, `{"name":"Demo Product","type":"SERVICE","category":"SOFTWARE","description":"A demo"}`)
	sameJSON(t, reqs[1].Body, `{"product_id":"PROD-NEW","name":"Demo Plan","description":"A plan","status":"ACTIVE",
		"billing_cycles":[
			{"frequency":{"interval_unit":"DAY","interval_count":7},"tenure_type":"TRIAL","sequence":1,"total_cycles":1,"pricing_scheme":{"fixed_price":{"value":"0.00","currency_code":"USD"}}},
			{"frequency":{"interval_unit":"MONTH","interval_count":1},"tenure_type":"REGULAR","sequence":2,"total_cycles":0,"pricing_scheme":{"fixed_price":{"value":"30.00","currency_code":"USD"}}}],
		"payment_preferences":{"auto_bill_outstanding":true,"setup_fee_failure_action":"CONTINUE","payment_failure_threshold":5}}`)
	sameJSON(t, reqs[2].Body, `{"plan_id":"P-NEW","quantity":"1","start_time":"2026-03-01T00:00:00Z","custom_id":"cust-1",
		"subscriber":{"name":{"given_name":"John"},"email_address":"john@x.test","shipping_address":{"name":{"full_name":"John Doe"},"address":{"address_line_1":"1 Main St","address_line_2":"","admin_area_2":"Town","admin_area_1":"CA","postal_code":"90210","country_code":"US"}}},
		"plan":{"payment_preferences":{"auto_bill_outstanding":true,"setup_fee":{"value":"9.99","currency_code":"USD"},"setup_fee_failure_action":"CONTINUE","payment_failure_threshold":5},"taxes":{"percentage":"19.00","inclusive":true}},
		"application_context":{"brand_name":"Acme","return_url":"r","cancel_url":"c"}}`)
}

func TestSubscriptionBuilderWithExistingPlan(t *testing.T) {
	f := newFake(t, func(int, rec) (int, string) { return 201, `{"id":"I-SUB"}` })
	setup, err := paypal.NewSubscriptionBuilder().AddBillingPlanByID("P-EXISTING").SetupSubscription(ctx(), newClient(t, f), "J", "j@x.test", time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	equal(t, len(f.api()), 1)
	equal(t, setup.BillingPlanID, "P-EXISTING")
	equal(t, setup.ProductID, "")
	sameJSON(t, f.last(t).Body, `{"plan_id":"P-EXISTING","quantity":"1","subscriber":{"name":{"given_name":"J"},"email_address":"j@x.test"}}`)

	// A new plan on an existing product.
	f = newFake(t, func(_ int, r rec) (int, string) { return 201, `{"id":"X-1"}` })
	setup, err = paypal.NewSubscriptionBuilder().AddProductByID("PROD-1").AddCustomPlan("n", "", "5", "week", 2, 3).SetupSubscription(ctx(), newClient(t, f), "J", "j@x.test", time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	equal(t, len(f.api()), 2)
	equal(t, setup.ProductID, "PROD-1")
	sameJSON(t, f.api()[0].Body, `{"product_id":"PROD-1","name":"n","status":"ACTIVE","billing_cycles":[{"frequency":{"interval_unit":"WEEK","interval_count":2},"tenure_type":"REGULAR","sequence":1,"total_cycles":3,"pricing_scheme":{"fixed_price":{"value":"5.00","currency_code":"USD"}}}],"payment_preferences":{"auto_bill_outstanding":true,"setup_fee_failure_action":"CONTINUE","payment_failure_threshold":3}}`)
}

func TestSubscriptionBuilderErrors(t *testing.T) {
	f := newFake(t, func(int, rec) (int, string) { return 201, `{"no":"id"}` })
	client := newClient(t, f)
	for name, b := range map[string]*paypal.SubscriptionBuilder{
		"nothing set":   paypal.NewSubscriptionBuilder(),
		"no product":    paypal.NewSubscriptionBuilder().AddMonthlyPlan("n", "", "1", 0),
		"bad interval":  paypal.NewSubscriptionBuilder().AddCustomPlan("n", "", "1", "decade", 1, 0),
		"bad trial":     paypal.NewSubscriptionBuilder().AddPlanTrialPricing("decade", 1, "0", 1),
		"bad price":     paypal.NewSubscriptionBuilder().AddProductByID("P").AddDailyPlan("n", "", "free", 0),
		"bad fee":       paypal.NewSubscriptionBuilder().AddSetupFee("x"),
		"bad tax":       paypal.NewSubscriptionBuilder().AddTaxes("x", false),
		"product no id": paypal.NewSubscriptionBuilder().AddProduct("n", "", "SERVICE", "SOFTWARE").AddWeeklyPlan("n", "", "1", 0),
	} {
		if _, err := b.SetupSubscription(ctx(), client, "J", "j@x.test", time.Time{}); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
	if _, err := paypal.NewSubscriptionBuilder().PlanBody("P", "USD"); err == nil {
		t.Fatal("PlanBody needs a new plan")
	}
	body, err := paypal.NewSubscriptionBuilder().AddProductByID("P").AddMonthlyPlan("n", "d", "1", 0).PlanBody("P", "USD")
	if err != nil || body["description"] != "d" {
		t.Fatalf("%v %v", body, err)
	}
}

func TestPlanPricingUpdateFindsTheSequences(t *testing.T) {
	f := newFake(t, func(_ int, r rec) (int, string) {
		if r.Method == "GET" {
			return 200, `{"id":"P1","billing_cycles":[
				{"tenure_type":"REGULAR","sequence":3},{"tenure_type":"TRIAL","sequence":2},{"tenure_type":"TRIAL","sequence":1}]}`
		}

		return 204, ""
	})
	client := newClient(t, f)

	err := paypal.NewPlanPricingUpdate("P1").AddPricingScheme("0", true, 0).AddPricingScheme("2.5", true, 0).AddPricingScheme("12", false, 0).Process(ctx(), client)
	if err != nil {
		t.Fatal(err)
	}
	reqs := f.api()
	equal(t, len(reqs), 2)
	equal(t, reqs[1].Path, "/v1/billing/plans/P1/update-pricing-schemes")
	sameJSON(t, reqs[1].Body, `{"pricing_schemes":[
		{"billing_cycle_sequence":1,"pricing_scheme":{"fixed_price":{"value":"0.00","currency_code":"USD"}}},
		{"billing_cycle_sequence":2,"pricing_scheme":{"fixed_price":{"value":"2.50","currency_code":"USD"}}},
		{"billing_cycle_sequence":3,"pricing_scheme":{"fixed_price":{"value":"12.00","currency_code":"USD"}}}]}`)

	// Explicit sequences skip the plan lookup, and the currency can be set.
	f2 := newFake(t, nil)
	if err := paypal.NewPlanPricingUpdate("P1").Currency("jpy").AddPricingScheme("100", false, 4).Process(ctx(), newClient(t, f2)); err != nil {
		t.Fatal(err)
	}
	equal(t, len(f2.api()), 1)
	sameJSON(t, f2.last(t).Body, `{"pricing_schemes":[{"billing_cycle_sequence":4,"pricing_scheme":{"fixed_price":{"value":"100","currency_code":"JPY"}}}]}`)

	// A third trial price has no trial cycle to go to; bad input is reported.
	if err := paypal.NewPlanPricingUpdate("P1").AddPricingScheme("1", true, 0).AddPricingScheme("1", true, 0).AddPricingScheme("1", true, 0).Process(ctx(), client); err == nil {
		t.Fatal("want an error")
	}
	for _, u := range []*paypal.PlanPricingUpdate{
		paypal.NewPlanPricingUpdate("P1").AddPricingScheme("1", false, 100),
		paypal.NewPlanPricingUpdate("P1").AddPricingScheme("x", false, 1),
	} {
		if err := u.Process(ctx(), client); !errors.Is(err, paypal.ErrInvalidArgument) {
			t.Fatal(err)
		}
	}
}
