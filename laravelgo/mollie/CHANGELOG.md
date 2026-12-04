# Changelog

## v0.1.0

Initial release: the Laravel Go adapter of the core `mollie` module.

- `mollie.New(configure...)` package: reads the `MOLLIE_*` variables of `config/mollie.php`, builds the client,
  registers it as a service. `mollie.From(ctx)` reaches the shared client (the counterpart of the Mollie facade).
- `mollie.Webhook(opts...)` route handler: validates `X-Mollie-Signature` and dispatches a `mollie.Event` to
  `laravel.Listen` listeners; `WithDispatcher` replaces the dispatcher. Answers 405, 413, 500, 401, 400 and 200.
- `mollie.LegacyWebhook(opts...)` route handler: fetches the payment by id and dispatches `LegacyPaymentWebhook`.
- `mollie:setup-webhook` command (`--name`, `--url`, `--events`, `--testmode`).
- `Package.Connect()` builds the Mollie Connect app from `MOLLIE_CLIENT_ID`, `MOLLIE_CLIENT_SECRET`, `MOLLIE_REDIRECT_URI`.
- Re-exports of the core types, constructors and error sentinels.

Requires core `mollie` v0.1.0 (the `require` line is raised when the core is tagged).
