# Changelog

## v0.2.0

### Added

- Webhook support: `VerifyChallenge` (GET handshake), `VerifySignature` (`X-Hub-Signature-256`, HMAC-SHA256 over the raw
  body), `ParseWebhook` with typed notification structs, `Webhook.Messages()` and `Webhook.Statuses()`,
  `StatusUpdate.Err()` and `WebhookError.APIError()`, and `NewWebhookHandler` (an `http.Handler`) with
  `WebhookConfig`, `WithMaxBodyBytes` and `WithWebhookLogger`.
- `Client.MarkAsRead(ctx, messageID)`.
- Sentinels `ErrMissingVerifyToken`, `ErrInvalidVerifyToken`, `ErrInvalidVerifyRequest`, `ErrMissingAppSecret`,
  `ErrInvalidSignature`, `ErrInvalidWebhook`, `ErrMissingMessageID`.

No existing API changed.

## v0.1.0

Initial release.
