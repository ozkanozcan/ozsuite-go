# mollie

The Mollie API for Go: payments, refunds, customers, mandates, subscriptions, orders, settlements, signed webhooks and
Mollie Connect, with a client that uses only the standard library and needs no framework. Part of OzSuite for Go.

Laravel Go counterpart of [`mollie/laravel-mollie`](https://github.com/mollie/laravel-mollie), created by Mollie B.V.
The PHP package wraps `mollie/mollie-api-php`; this module ports both layers, so the API client is included. The
adapter reads the same `MOLLIE_*` variables.

A community package, not an official Laravel package. This package is not affiliated with or endorsed by Mollie B.V.

For Laravel Go (config, service, webhook routes, event, command) use the adapter module,
see [laravelgo/mollie](../laravelgo/mollie). A Rust port exists as
[`laravel-mollie`](https://github.com/ozkanozcan/laravel-mollie-rust).

**Laravel Go compatibility:** the adapter module [laravelgo/mollie](../laravelgo/mollie) requires Laravel Go v0.3.0
since v0.1.1.

## Install

```shell
go get github.com/ozkanozcan/ozsuite-go/mollie
```

Requires Go 1.24 or newer. No dependencies outside the standard library.

## Usage

```go
client, err := mollie.New(mollie.NewConfig("test_dHar4XY7LxsDOtmnkVtjNVWXLSlXsM"))
if err != nil {
	return err // wraps mollie.ErrConfig
}

payment, err := client.CreatePayment(ctx, mollie.CreatePayment{
	Amount:      mollie.NewAmount("EUR", "10.00"),
	Description: "Order 12345",
	RedirectURL: "https://shop.example/return",
	WebhookURL:  "https://shop.example/webhooks/mollie",
})
// send the customer to payment.CheckoutURL()

page, err := client.ListPayments(ctx, mollie.NewQuery().Limit(10))
```

Money is a decimal string (`mollie.NewAmount`, `mollie.AmountFromMinor`). Bodies take anything JSON-encodable; the typed
create structs have an `Extra` map for fields they do not model. Resources keep their full JSON in `Raw`. Act for another
merchant with `client.WithToken(accessToken).WithTestmode(true)`.

Every POST carries an `Idempotency-Key`, so retries on 429 and connection errors cannot create duplicates.
`RetryPolicy` has the linear (default) and exponential strategies of the PHP SDK.

### Webhooks

Next-gen webhooks are signed (`X-Mollie-Signature: sha256=<hex>`, HMAC-SHA256 of the raw body):

```go
http.Handle("/webhooks/mollie", &mollie.WebhookHandler{
	Validator: mollie.NewSignatureValidator(mollie.ParseSecrets(os.Getenv("MOLLIE_WEBHOOK_SIGNING_SECRETS"))...),
	Handle: func(ctx context.Context, e mollie.Event) error {
		if e.Is("payment.paid") { /* e.EntityID */ }
		return nil
	},
})
```

Legacy (unsigned, `id=tr_...`) webhooks: `client.PaymentFromWebhook(ctx, body)` fetches the payment by id.

### Mollie Connect

```go
connect := mollie.NewConnect(clientID, clientSecret, redirectURI).WithScopes("profiles.read")
url := connect.AuthorizeURL(state)
token, err := connect.ExchangeCode(ctx, client, code)
merchant := client.WithToken(token.AccessToken)
```

## Testing

`molliletest` queues responses and records requests, like the PHP `Mollie::fake()`. Nothing touches the network.

## Coverage of the PHP package

| Feature | Status |
| --- | --- |
| API client of `mollie-api-php`: payments, refunds, captures, chargebacks | done |
| Customers, mandates, subscriptions | done |
| Orders and shipments (deprecated API) | done |
| Methods, settlements, balances, profiles, organizations, permissions | done |
| Payment links, Webhooks API, terminals | done |
| Linear and exponential retry strategies, idempotency | done |
| Webhook signature validation, next-gen events, legacy webhooks | done |
| Mollie Connect (the Socialite provider) | done (`Connect`) |
| `Mollie::fake()` | done (`molliletest`) |
| Sales invoices, onboarding, client links, Apple Pay sessions | not done |
| Laravel HTTP client adapter | not applicable (`Doer` interface) |

Estimated coverage of the PHP package including its integration (with the adapter): about 85 percent.

## Support and custom work

This package is built and maintained by [Özkan Özcan](https://ozkanozcan.com). See it running in the
[live demo](https://godemo.ozkanozcan.com).

Need a fix sooner, a custom feature, a port of another Laravel package, or a project moved to Laravel Go?
[Hire me](https://ozkanozcan.com/laravel-rust/?utm_source=github&utm_medium=readme&utm_campaign=ozsuite-go-mollie): I reply within one working day.

## License

MIT. See [LICENSE](LICENSE). The API mirrors `mollie/laravel-mollie` (MIT, Copyright (c) 2024 Mollie); its notice is in
[NOTICE](NOTICE).
