# Changelog

## v0.1.0

Initial release: a Go port of `mollie/laravel-mollie` and the Mollie API client it wraps.

- `mollie.New(cfg)` client: API key or OAuth access token, testmode, automatic `Idempotency-Key` on every POST,
  `WithToken`, `WithTestmode`, `WithHeader`, `WithIdempotencyKey`, `Request` for unwrapped endpoints.
- API groups: payments, refunds, captures, chargebacks, customers, mandates, subscriptions, orders and shipments,
  methods, settlements, balances, profiles, organizations, permissions, payment links, the Webhooks API, terminals.
- Typed resources keeping their full JSON in `Raw`, generic `Page[T]` with cursor helpers, `Query`, `Amount` with
  minor-unit conversion, typed create requests with `Extra`.
- `RetryPolicy` with the linear and exponential strategies of the PHP SDK, `Retry-After` handling for 429.
- Webhooks: `SignatureValidator` (HMAC-SHA256, several secrets and signatures, constant time), `Event`,
  `ParseLegacyWebhook`, `PaymentFromWebhook`, `WebhookHandler`.
- Mollie Connect: `Connect` (authorize URL, code exchange, refresh, revoke, organization as user).
- `molliletest` mock HTTP layer with assertions.
