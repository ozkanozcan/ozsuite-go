# Changelog

## v0.1.0

Initial release: the Laravel Go adapter of the core `paypal` module.

- `paypal.New(configure...)` package: reads the `PAYPAL_*` variables, builds the client, registers it as a service.
  `paypal.From(ctx)` reaches the shared client (the counterpart of the PayPal facade).
- `paypal.Webhook(opts...)` route handler: verifies the signature (API or local, `PAYPAL_WEBHOOK_VERIFICATION`) and
  dispatches a `paypal.WebhookEvent` to `laravel.Listen` listeners. Answers 405, 413, 400, 401, 500 and 200.
- Re-exports of the core types, constructors and error sentinels.

Requires core `paypal` v0.1.0 (the `require` line is raised when the core is tagged).
