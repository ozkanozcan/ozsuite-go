# Changelog

## v0.2.0

### Added

- Environment variables `WHATSAPP_VERIFY_TOKEN` and `WHATSAPP_APP_SECRET` (`Config.VerifyToken`, `Config.AppSecret`),
  redacted in `Config.String()`. Neither is required to start the application.
- `WebhookVerify()` and `WebhookReceive(fn)` handlers for `routes/api.go`, built on the core webhook handler. Routes are
  never registered automatically.
- Re-exports of the core webhook types, `ParseWebhook`, `VerifySignature`, `VerifyChallenge`, `WithMaxBodyBytes`,
  `WithWebhookLogger`, the `Status*` constants and the new error sentinels. `Client.MarkAsRead` is available through
  the re-exported `Client`.
- Requires core `v0.2.0` (tag the core first, then update the `require` line).

## v0.1.0

Initial release.
