// Package mollie is a Mollie API client for Go: payments, refunds, captures, chargebacks, customers,
// mandates, subscriptions, orders, methods, settlements, balances, profiles, payment links, webhooks
// with signature validation, and Mollie Connect (OAuth). It uses only the standard library and needs
// no framework.
//
// It is the Go counterpart of the PHP package mollie/laravel-mollie, created by Mollie B.V. The PHP
// package wraps mollie/mollie-api-php; this module ports both layers. The Laravel Go adapter reads the
// same MOLLIE_* variables. This is a community package, not an official Laravel package, and it is
// not affiliated with or endorsed by Mollie B.V.
//
//	client, err := mollie.New(mollie.NewConfig("test_dHar4XY7LxsDOtmnkVtjNVWXLSlXsM"))
//	if err != nil {
//		return err // wraps mollie.ErrConfig
//	}
//
//	payment, err := client.CreatePayment(ctx, mollie.CreatePayment{
//		Amount:      mollie.NewAmount("EUR", "10.00"),
//		Description: "Order 12345",
//		RedirectURL: "https://shop.example/return",
//	})
//	// send the customer to payment.CheckoutURL()
//
// Money is always a decimal string, never a float. Bodies take anything JSON-encodable (the typed
// request structs, or map[string]any). Answers are typed and keep their complete JSON in Raw.
//
// Every POST carries an Idempotency-Key (generated unless you set one), so retries on HTTP 429 and
// connection errors can never create a second payment. See RetryPolicy for the linear and exponential
// strategies of the PHP SDK.
//
// The Client methods are grouped in the files api_*.go; Request reaches any endpoint that is not wrapped.
package mollie
