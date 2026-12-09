# paypal

The PayPal REST API for Go: orders, payments, subscriptions, invoices, payouts, disputes, webhooks and more, with
a client that uses only the standard library and needs no framework. Part of OzSuite for Go.

Laravel Go counterpart of [`srmklive/paypal`](https://github.com/blendbyte/laravel-paypal), created by Raza Mehdi
and maintained by [Blendbyte](https://www.blendbyte.com). Method names follow the PHP package in Go style
(`createOrder()` is `CreateOrder`), and the adapter reads the same `PAYPAL_*` variables.

A community package, not an official Laravel package. This package is not affiliated with or endorsed by PayPal,
Inc. "PayPal" is a trademark of PayPal, Inc.

For Laravel Go (config, service, webhook route and event) use the adapter module,
see [laravelgo/paypal](../laravelgo/paypal). A Rust port with the same feature set exists as
[`laravel-paypal-rest`](https://github.com/ozkanozcan/laravel-paypal-rest-rust).

**Laravel Go compatibility:** the adapter module [laravelgo/paypal](../laravelgo/paypal) requires Laravel Go v0.3.0
since v0.1.1.

## Install

```shell
go get github.com/ozkanozcan/ozsuite-go/paypal
```

Requires Go 1.24 or newer. No dependencies outside the standard library.

## Usage

```go
client, err := paypal.New(paypal.SandboxConfig(clientID, clientSecret))
if err != nil {
	return err // wraps paypal.ErrConfig
}

price, _ := paypal.NewMoney("19.99", "USD")
order, err := client.CreateOrder(ctx, paypal.CaptureOrderRequest().
	AddPurchaseUnit(paypal.NewPurchaseUnit(price)))

// Send the buyer to order.ApproveLink(), then capture:
order, err = client.WithIdempotencyKey("").CapturePaymentOrder(ctx, order.ID, nil)
captureID := order.CaptureID()
```

Bodies take anything JSON-encodable: the typed request structs, or `paypal.Object` literals
(`map[string]any`) for the large PayPal objects. Common answers are typed (`Order`, `Capture`,
`Authorization`, `Refund`, `Subscription`) and keep the complete JSON in `Raw()`, with `Field(name, &dst)` for a field the
type does not model. The other calls return `paypal.Object`. Calls that PayPal answers with `204 No Content` return
only an error. `client.Request(ctx, method, path, body, &out)` and `client.SendRaw(...)` reach any endpoint
that is not wrapped yet.

### Handles

The PHP setters return a new handle and leave the original unchanged, so concurrent requests never share state:

```go
eur, err := client.WithCurrency("EUR")                      // setCurrency()
page := client.WithPage(2).WithPageSize(50)                 // setCurrentPage(), setPageSize()
partner := client.WithPartnerAttributionID("BN")            // setPartnerAttributionId()
once := client.WithIdempotencyKey("")                       // withIdempotencyKey(), UUID v4
custom := client.WithHeader("Prefer", "return=representation")
```

All handles share the HTTP connection pool, the cached access token and the configuration. A client is safe for
concurrent use.

### Errors and retries

API errors are `*paypal.APIError` with PayPal's name, message, debug id and details:

```go
var apiErr *paypal.APIError
if errors.As(err, &apiErr) && apiErr.Issue() == "INSTRUMENT_DECLINED" { /* ask for another card */ }
errors.Is(err, paypal.ErrNotFound)      // also ErrUnauthorized, ErrUnprocessable, ErrRateLimited
errors.Is(err, paypal.ErrConfig)        // missing credentials, unsupported currency
errors.Is(err, paypal.ErrInvalidArgument) // found before any request: bad amount, bad filter, bad file type
```

Requests are retried on 5xx, 429 (honoring `Retry-After` up to 10 seconds) and connection errors with exponential
backoff (500 ms, 1 s, 2 s, up to 8 s). `POST` and `PATCH` are only retried with an idempotency key, so a retry can never
capture or pay twice. Timeouts are retried only for requests that are safe to repeat. Access tokens are cached,
refreshed 60 seconds before they expire, fetched once even under concurrent calls, and refreshed once after a `401`.
The default HTTP client never follows redirects, so the `Authorization` header cannot leak to another host.
`WithRetryPolicy`, `WithHTTPClient`, `WithTransport` and `WithLogger` customize the client.

### Money

Amounts are decimal strings, never floats. Methods that take an amount accept a decimal string and format it for the
handle's currency (`JPY`, `HUF` and `TWD` have no decimals), rounding half away from zero with exact arithmetic
(`math/big`). Exponents, fractions and garbage are refused before any request is sent.

```go
paypal.NewMoney("10.5", "USD")      // {"currency_code":"USD","value":"10.50"}
paypal.MoneyFromMinor(1999, "EUR")  // 19.99
paypal.FormatAmount("100.5", "JPY") // "101"
client.RefundCapturedPayment(ctx, captureID, "INV-1", "5.25", "Sorry")
```

### Payment sources and experience context

```go
source := paypal.NewPaymentSource().
	PayPal(paypal.Object{}).
	ExperienceContext(paypal.NewExperienceContext().
		BrandName("Acme").UserAction("PAY_NOW").
		ReturnAndCancelURL("https://acme.test/ok", "https://acme.test/cancel"))

order, err := client.CreateOrderWithPaymentSource(ctx, body, source)
```

The context and `StoredCredential` are filtered to the fields each payment method accepts, as in the PHP helpers.
Cards support `CardBillingAddress`, `CardVaulting` and `CardVerification`; `SendPaymentMethodRequest` vaults a source
as a payment or setup token.

### Subscriptions

```go
setup, err := paypal.NewSubscriptionBuilder().
	AddProduct("Demo Product", "Demo Product", "SERVICE", "SOFTWARE").
	AddPlanTrialPricing("DAY", 7, "0", 1).
	AddMonthlyPlan("Demo Plan", "Demo Plan", "30", 0).
	AddSetupFee("9.99").
	SetupSubscription(ctx, client, "John Doe", "john@example.com", time.Time{})
// setup.ApproveLink(), setup.BillingPlanID, setup.ProductID

plan, err := paypal.NewBillingPlanBuilder().
	ForProduct("PROD-XXCD1234QWER65782").Named("Pro", "Pro plan").
	TrialMonthly("0", 1).Monthly("9.99", 0).WithTax("8.875", false).
	Create(ctx, client)
```

`PlanPricingUpdate` changes a plan's prices and finds the billing cycle sequences for you. Builders collect the first
invalid input and report it from `Build`, `Create` or `SetupSubscription`, before any request.

### Invoice search

```go
results, err := client.SearchInvoices(ctx, paypal.NewInvoiceSearchFilters().
	RecipientEmail("bill-me@example.com").
	Status("PAID", "SENT").
	DateRange("2026-01-01", "2026-01-31", "invoice_date"))
```

### Dispute evidence

```go
files, err := paypal.EvidenceFromPaths("receipt.pdf", "photo.jpg")
_, err = client.ProvideDisputeEvidence(ctx, disputeID, files, []paypal.Object{{"evidence_type": "PROOF_OF_FULFILLMENT"}})
```

Files are checked before upload: JPG, GIF, PNG and PDF only, 10 MB each, 50 MB per request.

## Webhooks

`paypal.WebhookHandler` is an `http.Handler` that verifies PayPal's signature and calls your function:

```go
http.Handle("POST /paypal/webhook", &paypal.WebhookHandler{
	Client:    client,
	WebhookID: os.Getenv("PAYPAL_WEBHOOK_ID"), // empty: Config.WebhookID
	Local:     false,                          // true: verify with the signing certificate
	Handle: func(ctx context.Context, e paypal.WebhookEvent) error {
		if e.Is("PAYMENT.CAPTURE.COMPLETED") {
			var capture paypal.Capture
			if err := e.ResourceAs(&capture); err != nil { return err }
			// mark the order paid
		}
		return nil
	},
})
```

It answers `405` (not POST), `413` (body over 1 MiB), `400` (not a JSON object, or missing signature headers), `401`
(signature rejected), `500` (no webhook id, the verification call failed, or `Handle` returned an error, so PayPal
retries; make it idempotent, `WebhookEvent.ID` is unique) and `200`. `handler.Verify(r)` verifies inside your own handler.

Without the handler, call `client.VerifyWebhook(ctx, headers, webhookID, rawBody)` (through PayPal's API) or
`client.VerifyWebhookLocally(...)`. The raw body is sent to PayPal byte for byte, because re-encoding it breaks the
signature. Local verification checks that the certificate URL is `https` on a PayPal host, never follows a redirect off
those hosts, caches the certificate and checks the `SHA256withRSA` signature of
`transmission-id|time|webhook-id|crc32(body)`. Like the PHP package, it trusts the certificate because of the PayPal URL
it comes from. `paypal.VerifyWithCertificate` checks a signature against a PEM you supply, with no network.

Classic IPN messages are verified with `client.VerifyIPN(ctx, rawBody)`, which posts them back to PayPal and returns
`paypal.IPNVerified` or `paypal.IPNInvalid`.

## API coverage

| Group | Methods |
| --- | --- |
| Orders v2 | `CreateOrder`, `CreateOrderWithPaymentSource`, `ShowOrderDetails`, `UpdateOrder`, `ConfirmOrder`, `SetupOrderConfirmation`, `AuthorizePaymentOrder`, `CapturePaymentOrder`, order tracking (`AddTrackingForOrder`, `UpdateTrackingForOrder`, `CancelTrackingForOrder`) |
| Payments v2 | authorizations (show, capture, reauthorize, void), captures (show, refund, refund in full), `ShowRefundDetails`, `FindEligiblePaymentMethods` |
| Subscriptions | create, update, show, activate, reactivate, cancel, suspend, `IsSubscriptionActive`, capture, revise, transactions, `SubscriptionBuilder` |
| Billing plans | create, list, list for product, update, show, activate, deactivate, pricing schemes, `BillingPlanBuilder`, `PlanPricingUpdate` |
| Catalog products | create, list, update, show |
| Invoicing v2 | invoices (create, list, send, remind, cancel, payments, refunds, QR code, next number, show, update, delete), templates, search with `InvoiceSearchFilters` |
| Webhooks | create, list, update, show, delete, event types, events (list, show, resend, simulate), signature verification (API and local) |
| Payouts | batch payouts, payout items, cancel unclaimed, referenced payouts |
| Disputes | list, show, update, acknowledge return, evidence and appeal uploads, supporting info, offers, escalate, accept claim, sandbox status and settlement, messages |
| Tracking | batch, add, list, update, show |
| Partner referrals | create, show, seller tracking, seller status, merchant credentials |
| Identity | userinfo, SCIM users, merchant applications, account properties, client token, Fastlane client token |
| Reporting | transactions (filters, date range, type, status, single transaction), balances |
| Vault v3 | payment tokens, setup tokens, `SendPaymentMethodRequest` |
| Billing agreements | agreement tokens, agreements (create, update, show, cancel) |
| Web profiles | list, create, update, patch, show, delete |

## Coverage of srmklive/paypal

| PHP feature | Go |
| --- | --- |
| All REST API groups listed above (about 150 API methods) | done |
| OAuth token cache with refresh | done (also single-flight and a refresh after 401) |
| Retry policy with exponential backoff and idempotency keys | done |
| Amount helper, decimal strings | done (exact `math/big`, no floats) |
| `PayPalExperienceContext`, payment sources, stored credentials | done |
| Subscription helpers, `BillingPlanBuilder`, plan pricing updates | done |
| Invoice search filters | done |
| Webhook verification through the API | done |
| Local webhook verification (CRC32 and RSA) | done |
| `WebhookEvent` value object | done (the adapter dispatches it) |
| Classic IPN verification | done |
| `MockPayPalClient` | done (`paypaltest.Mock`) |
| Custom HTTP client (`setClient`) | done (`WithHTTPClient`) |
| `withExceptions()` and `withoutExceptions()` | not applicable: Go returns errors |
| `setApiCredentials()` at runtime | not needed: build a new client with `New` |
| Laravel facade, config publishing, translations | not applicable here; the adapter covers config and the service |
| Laravel service provider, config, webhook event | adapter module |

Estimated coverage of the PHP package: about 95% (the rest is Laravel-only plumbing or PHP idioms that Go replaces).

## Testing

`paypaltest.Mock` is the counterpart of the PHP `MockPayPalClient`: queue responses, get a ready client with a fake
token, and assert on the recorded requests. Nothing touches the network.

```go
mock := paypaltest.New()
mock.AddResponse(map[string]any{"id": "5O190127TN364715T", "status": "CREATED"}, 201)

client, _ := mock.Client()
order, _ := client.ShowOrderDetails(ctx, "5O190127TN364715T")

mock.LastRequest().Path() // "/v2/checkout/orders/5O190127TN364715T"
```

The package's own tests run against `httptest` servers and never call PayPal.

## Support and custom work

This package is built and maintained by [Özkan Özcan](https://ozkanozcan.com). See it running in the
[live demo](https://godemo.ozkanozcan.com).

Need a fix sooner, a custom feature, a port of another Laravel package, or a project moved to Laravel Go?
[Hire me](https://ozkanozcan.com/laravel-rust/?utm_source=github&utm_medium=readme&utm_campaign=ozsuite-go-paypal): I reply within one working day.

## License

MIT. See [LICENSE](LICENSE). The original PHP package's license is kept in [NOTICE](NOTICE).
