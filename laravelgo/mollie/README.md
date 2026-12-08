# laravelgo/mollie

Mollie for [Laravel Go](https://laravel.com/go). A thin adapter over the framework-independent
[mollie](../../mollie) core module. Part of OzSuite for Go.

Laravel Go counterpart of [`mollie/laravel-mollie`](https://github.com/mollie/laravel-mollie), created by Mollie B.V.

A community package, not an official Laravel package. Laravel Go is pre-1.0, so its API may change; all framework code
lives in this module, the core does not depend on it. This package is not affiliated with or endorsed by Mollie B.V.

## Install

```shell
go get github.com/ozkanozcan/ozsuite-go/laravelgo/mollie
```

Requires Go 1.27 and Laravel Go v0.1.0 or newer; tested with v0.3.0. List the package in `bootstrap/app.go` (Laravel Go has no package
auto-discovery, which is what the PHP service provider's registration becomes):

```go
func Options() laravel.Options {
	return laravel.Options{
		Packages: []laravel.Package{mollie.New()},
	}
}
```

`mollie.New` accepts functions that change the settings after they are read from the environment:

```go
mollie.New(func(cfg *mollie.Config) { cfg.Retry.MaxRetries = 0 })
```

Reach the shared client with `mollie.From(ctx)` (the `Mollie` facade): one connection pool for the application.

## Configuration

| Variable | Default | Meaning |
| --- | --- | --- |
| `MOLLIE_KEY` | | API key (`test_...`, `live_...`) or OAuth access token (required) |
| `MOLLIE_RETRY_STRATEGY` | `linear` | `linear` or `exponential` |
| `MOLLIE_RETRY_MAX_RETRIES` | `5` | Retries (0 disables) |
| `MOLLIE_RETRY_DELAY_MS` | `1000` | Base delay |
| `MOLLIE_RETRY_EXPONENTIAL_MULTIPLIER` | `2.0` | Exponential growth |
| `MOLLIE_RETRY_EXPONENTIAL_MAX_DELAY_MS` | `30000` | Longest delay and longest `Retry-After` waited for |
| `MOLLIE_RETRY_EXPONENTIAL_JITTER` | `true` | Randomise delays |
| `MOLLIE_WEBHOOKS_ENABLED` | `false` | Advisory: you mount the route yourself |
| `MOLLIE_WEBHOOKS_PATH` | `/webhooks/mollie` | Path shown by `mollie:setup-webhook` |
| `MOLLIE_WEBHOOK_SIGNING_SECRETS` | | Comma separated signing secrets |
| `MOLLIE_TESTMODE` | | Send `testmode` (access tokens only) |
| `MOLLIE_IDEMPOTENCY` | `true` | `Idempotency-Key` on every POST |
| `MOLLIE_API_URL` | | API host override |
| `MOLLIE_TIMEOUT` / `MOLLIE_CONNECT_TIMEOUT` | `30` / `10` | Seconds |
| `MOLLIE_CLIENT_ID`, `MOLLIE_CLIENT_SECRET`, `MOLLIE_REDIRECT_URI` | | Mollie Connect app (`pkg.Connect()`) |
| `MOLLIE_LOGGING` | `false` | Log retries at debug level |

Differences from the PHP config: `MOLLIE_KEY` has no placeholder default (a missing key stops the application with a
clear error).

## Webhooks

```go
// routes/api.go (no CSRF check: Mollie sends no CSRF token)
route.Post("/webhooks/mollie", mollie.Webhook())

// anywhere: a listener
laravel.Listen(func(ctx context.Context, e mollie.Event) error {
	if e.Is("payment.paid") { /* e.EntityID */ }
	return nil
})
```

`mollie.Webhook` validates the signature and answers 405, 413, 500 (no signing secret, or a failing listener, so Mollie
retries), 401, 400 and 200. `mollie.WithDispatcher` replaces the event dispatch. `mollie.LegacyWebhook()` handles the
older unsigned `id=tr_...` webhooks by fetching the payment and dispatching `mollie.LegacyPaymentWebhook`.

## Command

```shell
go run . mollie:setup-webhook --url=https://shop.example/webhooks/mollie --events=payment.paid --testmode=no
```

Creates the webhook and prints the `MOLLIE_WEBHOOK_SIGNING_SECRETS` line. Needs an access token with `webhooks.write`.

## Coverage of the PHP package

| Feature | Status |
| --- | --- |
| `config/mollie.php` keys (key, retry, webhooks) | done (`MOLLIE_*`) |
| Service provider, client binding, facade | done (`Package`, `From`) |
| Webhook controller, signature middleware | done (`Webhook`) |
| Dispatcher contract, event dispatcher | done (`WithDispatcher`, `laravel.Listen`) |
| `mollie:setup-webhook` | done, non-interactive (flags instead of prompts) |
| Route registration from config | not applicable (Laravel Go packages do not register routes) |
| Typed per-event classes | partial (one `Event` with `Is` and `Entity`) |
| Socialite provider | done as `Connect` in the core (no Socialite in Go) |
| API client | done (core module) |

Estimated coverage including the core module: about 85 percent.

## License

MIT. See [LICENSE](LICENSE). The API mirrors `mollie/laravel-mollie` (MIT, Copyright (c) 2024 Mollie); its notice is in
[NOTICE](NOTICE).
