// Package paypal is a PayPal REST API client for Go: orders, payments, subscriptions, invoices, payouts,
// disputes, webhooks and more. It uses only the standard library and needs no framework.
//
// It is the Go counterpart of the PHP package srmklive/paypal (blendbyte/laravel-paypal), created by
// Raza Mehdi and maintained by Blendbyte. Method names follow the PHP package in Go style
// (createOrder() is CreateOrder), and the Laravel Go adapter reads the same PAYPAL_* variables. This is
// a community package, not an official Laravel package, and it is not affiliated with or endorsed by
// PayPal, Inc.
//
//	client, err := paypal.New(paypal.SandboxConfig(clientID, clientSecret))
//	if err != nil {
//		return err // wraps paypal.ErrConfig
//	}
//
//	unit, _ := paypal.NewMoney("19.99", "USD")
//	order, err := client.CreateOrder(ctx, paypal.CaptureOrderRequest().
//		AddPurchaseUnit(paypal.NewPurchaseUnit(unit)))
//	// send the buyer to order.ApproveLink(), then capture:
//	order, err = client.WithIdempotencyKey("").CapturePaymentOrder(ctx, order.ID, nil)
//
// Money is always a decimal string, never a float. Bodies take anything JSON-encodable (the typed
// request structs, or paypal.Object literals for the large PayPal objects). Common answers are typed
// (Order, Capture, Authorization, Refund, Subscription) and keep their complete JSON in Raw; the others
// are Objects. Calls PayPal answers with 204 No Content return only an error.
//
// Access tokens are cached and refreshed before they expire (and once after a 401). Requests are retried
// on 5xx, 429 and connection errors with exponential backoff; POST and PATCH are only retried with an
// idempotency key. See RetryPolicy.
//
// The Client methods are grouped in the files api_*.go; Request reaches any endpoint that is not wrapped.
package paypal
