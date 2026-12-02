# Changelog

## v0.2.0

### Added
- `telegram.Webhook(fn, opts...)`, a Laravel Go route handler for Telegram webhook updates. It uses the secret from `TELEGRAM_WEBHOOK_SECRET`, answers 405, 401, 413, 400, 500 (when `fn` fails, so Telegram retries) and 200, and gives `fn` the request context. No route is registered automatically.
- `TELEGRAM_WEBHOOK_SECRET` setting (`Config.WebhookSecret`, `Package.WebhookSecret()`). It is optional at boot, but a malformed value stops the application, and `Webhook` refuses to serve without it.
- Re-exports of the core v0.2.0 webhook API: `Update`, `UpdateKind` and its constants, `IncomingMessage`, `User`, `Chat`, `MessageEntity`, `PhotoSize`, `Document`, `CallbackQuery`, `ChatMemberUpdated`, `ChatMember`, `WebhookConfig`, `WebhookInfo`, `CallbackAnswer`, `WebhookOption`, `WithMaxBodyBytes`, `VerifySecretToken`, `ParseUpdate`, `SecretTokenHeader` and the new error sentinels. `Client` gains `SetWebhook`, `DeleteWebhook`, `GetWebhookInfo` and `AnswerCallbackQuery` through the core.

Requires core `telegram` v0.2.0 (the `require` line is raised when the core is tagged). No existing API changed.

## v0.1.0

Initial release.
