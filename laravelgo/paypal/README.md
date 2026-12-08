# laravelgo/paypal

The PayPal REST API for [Laravel Go](https://laravel.com/go). A thin adapter over the framework-independent
[paypal](../../paypal) core module. Part of OzSuite for Go.

Laravel Go counterpart of [`srmklive/paypal`](https://github.com/blendbyte/laravel-paypal), created by Raza Mehdi and
maintained by [Blendbyte](https://www.blendbyte.com).

A community package, not an official Laravel package. Laravel Go is pre-1.0, so its API may change; all framework code
lives in this module, the core does not depend on it. This package is not affiliated with or endorsed by PayPal, Inc.

## Install

```shell
go get github.com/ozkanozcan/ozsuite-go/laravelgo/paypal
```

Requires Go 1.27 and Laravel Go v0.1.0 or newer; tested with v0.3.0. List the package in `bootstrap/app.go` (Laravel Go has no package
auto-discovery, which is what the PHP service provider's registration becomes):

```go
import (
	laravel "go.laravel.com"

	"github.com/ozkanozcan/ozsuite-go/laravelgo/paypal"
)

func Options() laravel.Options {
	return laravel.Options{
		Packages: []laravel.Package{paypal.New()},
	}
}
```

`paypal.New` accepts functions that change the settings after they are read from the environment:

```go
paypal.New(func(cfg *paypal.Config) { cfg.MaxRetries = 0 })
```

## Configuration

Put the settings in `.env` (see [.env.example](.env.example)), the same names as `config/paypal.php` of the PHP package.
`Register` returns an error, so the application refuses to start, when the active mode has no client id or secret or the
currency is not supported.

| Variable | Default | Meaning |
| --- | --- | --- |
| `PAYPAL_MODE` | `sandbox` | `sandbox` or `live` (anything else is `live`, like the PHP package) |
| `PAYPAL_SANDBOX_CLIENT_ID` | none | Sandbox REST app client id |
| `PAYPAL_SANDBOX_CLIENT_SECRET` | none | Sandbox client secret. Never logged. |
| `PAYPAL_SANDBOX_APP_ID` | `APP-80W284485P519543T` | Sandbox app id (fixed by PayPal) |
| `PAYPAL_LIVE_CLIENT_ID` | none | Live client id |
| `PAYPAL_LIVE_CLIENT_SECRET` | none | Live client secret. Never logged. |
| `PAYPAL_LIVE_APP_ID` | none | Live app id (`APP-...`) |
| `PAYPAL_PAYMENT_ACTION` | `Sale` | Default intent: `Sale` (`CAPTURE`) or `Authorization` (`AUTHORIZE`) |
| `PAYPAL_CURRENCY` | `USD` | Currency of the amount helpers (the 25 currencies PayPal supports) |
| `PAYPAL_NOTIFY_URL` | none | Default notification URL |
| `PAYPAL_LOCALE` | `en_US` | Sent as `Accept-Language` |
| `PAYPAL_VALIDATE_SSL` | `true` | Validate TLS certificates |
| `PAYPAL_TIMEOUT` | `30` | Total request timeout in seconds |
| `PAYPAL_CONNECT_TIMEOUT` | `10` | Connect timeout in seconds |
| `PAYPAL_MAX_RETRIES` | `2` | Retries on 5xx, 429 and connection errors (0 disables). `POST` and `PATCH` only with an idempotency key. |
| `PAYPAL_WEBHOOK_ID` | none | Webhook id used to verify incoming webhooks |
| `PAYPAL_WEBHOOK_VERIFICATION` | `api` | `api` (PayPal's verify-webhook-signature) or `local` (signing certificate) |
| `PAYPAL_LOGGING` | `false` | One debug log line per retry through `slog`. Tokens and bodies are never logged. |
| `PAYPAL_API_URL` | none | API base URL override, for proxies and tests. Also `Config.APIURL`. |

`Config.HTTPClient` (not an environment variable) replaces the HTTP client of the core module.

## Using the client

`paypal.From(ctx)` is the counterpart of the PayPal facade: it returns the application's shared client, one connection
pool and one cached access token. Like `laravel.ServicesOf` it panics when the package is not installed.

```go
func (c CheckoutController) Create(r *web.Request) *web.Response {
	pp := paypal.From(r)

	price, _ := paypal.NewMoney("19.99", "USD")
	order, err := pp.CreateOrder(r, paypal.CaptureOrderRequest().
		AddPurchaseUnit(paypal.NewPurchaseUnit(price)))
	if err != nil {
		return web.Fail(err)
	}

	return web.Redirect(order.ApproveLink())
}

// After the buyer approves:
order, err := paypal.From(ctx).WithIdempotencyKey("").CapturePaymentOrder(ctx, orderID, nil)
```

See the [core README](../../paypal/README.md) for the whole API: orders, payments, subscriptions and the builders,
invoices, payouts, disputes, vault tokens, reporting, money handling, errors and retries. The adapter re-exports the
common types (`Client`, `Object`, `Money`, `Order`, `Capture`, `Refund`, `Subscription`, `PaymentSource`,
`ExperienceContext`, the builders, `APIError`, `WebhookEvent`), their constructors and the error sentinels; import
`github.com/ozkanozcan/ozsuite-go/paypal` for the rest.

## Webhooks

Set `PAYPAL_WEBHOOK_ID` to the id of the webhook in your PayPal app and mount `paypal.Webhook()` on a route. The
package never registers a route itself.

```go
// routes/api.go - answers at /api/paypal/webhook, stateless, no CSRF check.
func API(route *routing.Router, cfg *config.Config) {
	route.Post("/paypal/webhook", paypal.Webhook())
}
```

The handler verifies the signature (through PayPal's API, or locally with `PAYPAL_WEBHOOK_VERIFICATION=local`) and
dispatches a `paypal.WebhookEvent`. Listen for it like any Laravel Go event:

```go
// bootstrap/app.go
Listeners: []laravel.Listener{
	laravel.Listen(func(ctx context.Context, e paypal.WebhookEvent) error {
		if e.Is("PAYMENT.CAPTURE.COMPLETED") {
			var capture paypal.Capture
			if err := e.ResourceAs(&capture); err != nil {
				return err
			}
			// mark the order paid; paypal.From(ctx) works here
		}

		return nil
	}),
},
```

It answers `405` (not POST), `413` (body over 1 MiB, `paypal.WithMaxBodyBytes(n)` changes it), `400` (not a JSON object, or
missing signature headers), `401` (signature rejected), `500` (no webhook id, the verification call failed, or a
listener returned an error, so PayPal redelivers the event: make listeners idempotent, `WebhookEvent.ID` is unique)
and `200`. `paypal.WithHandler(fn)` also calls a function with every verified event after the dispatch.

CSRF: PayPal is not a browser and sends no CSRF token. Routes in `routes/api.go` and in `Bare` routes
(`laravel.Routes{Bare: ...}`, for a path outside `/api`) have no CSRF check, which is what Laravel Go's docs recommend
for webhooks. If you must use `routes/web.go`, exclude the path with
`route.Post(...).Without(middleware.ValidateCSRFToken{})`.

The raw request body is sent to PayPal byte for byte for API verification, and its CRC32 is checked for local
verification, so do not put a body-rewriting middleware in front of the route.

## Testing

Point the package at a local server with `PAYPAL_API_URL`, or give it the mock of the core module:

```go
mock := paypaltest.New() // github.com/ozkanozcan/ozsuite-go/paypal/paypaltest
mock.AddResponse(map[string]any{"access_token": "t", "token_type": "Bearer", "expires_in": 32400}, 200) // the token
mock.AddResponse(map[string]any{"id": "ORD-1", "status": "CREATED"}, 201)

client := laraveltest.New(t, laravel.Options{
	Packages: []laravel.Package{paypal.New(func(cfg *paypal.Config) { cfg.HTTPClient = mock })},
}, laraveltest.Env(map[string]string{
	"PAYPAL_SANDBOX_CLIENT_ID": "id", "PAYPAL_SANDBOX_CLIENT_SECRET": "secret",
}))
order, err := paypal.From(client.Context()).ShowOrderDetails(client.Context(), "ORD-1")
mock.LastRequest().Path() // "/v2/checkout/orders/ORD-1"
```

To assert on webhook events without running listeners, install `eventtest.New(client)` and use
`AssertDispatched(func(e paypal.WebhookEvent) bool { ... })`. Webhook routes are tested by posting to them:

```go
client.WithHeader("PAYPAL-TRANSMISSION-ID", "tx-1"). /* ... the other four signature headers ... */
	PostBody("/api/paypal/webhook", "application/json", body).AssertOK()
```

## Coverage

See the [core README](../../paypal/README.md#coverage-of-srmklivepaypal). The Laravel part of the PHP package is covered
as follows:

| PHP feature | Go |
| --- | --- |
| `config/paypal.php` and the `PAYPAL_*` variables | done (`Config`, `.env.example`) |
| Service provider, `paypal_client` singleton | done (`paypal.New()`, `paypal.From(ctx)`) |
| `PayPal` facade | done (`paypal.From(ctx)`) |
| `WebhookEvent` event | done (dispatched by `paypal.Webhook()`) |
| Webhook verification (API and local) | done (`PAYPAL_WEBHOOK_VERIFICATION`) |
| Translations (`lang/`) | not applicable: the package returns PayPal's English messages |
| Artisan commands | none in the PHP package |

Estimated coverage of the PHP package's Laravel integration: 100% of what it has; overall with the core, about 95%.

## License

MIT. See [LICENSE](LICENSE). The original PHP package's license is kept in [NOTICE](NOTICE).
