# Changelog

## v0.2.1

Requires core `telegram` v0.2.1 (the `require` line is raised when the core is tagged). Additive; defaults are unchanged.

### Added
- `telegram.WebhookHandler(fn, opts...)`, `Webhook` as a standard `http.Handler` for `route.Handle("POST /telegram/webhook", ...)`. Laravel Go does not parse the body of such a route, so the secret token is checked before the body is read. A route registered with `route.Post` has its JSON body parsed by the framework first, so a body that is not JSON gets the framework's `400` before the secret is looked at; `Webhook` documents this.
- Re-exports of the core v0.2.1 webhook options `WithInvalidSecretStatus`, `WithInvalidSecretJSON`, `WithOKJSON`, `WithAcknowledgeFailures` and `WithWebhookLogger`; `Webhook` and `WebhookHandler` accept them. `Client.RequestRaw` is available through `telegram.From(ctx)`, with the types `APIResponse` and `ResponseParameters`.

## v0.2.0

### Added
- `telegram.Webhook(fn, opts...)`, a Laravel Go route handler for Telegram webhook updates. It uses the secret from `TELEGRAM_WEBHOOK_SECRET`, answers 405, 401, 413, 400, 500 (when `fn` fails, so Telegram retries) and 200, and gives `fn` the request context. No route is registered automatically.
- `TELEGRAM_WEBHOOK_SECRET` setting (`Config.WebhookSecret`, `Package.WebhookSecret()`). It is optional at boot, but a malformed value stops the application, and `Webhook` refuses to serve without it.
- Re-exports of the core v0.2.0 webhook API: `Update`, `UpdateKind` and its constants, `IncomingMessage`, `User`, `Chat`, `MessageEntity`, `PhotoSize`, `Document`, `CallbackQuery`, `ChatMemberUpdated`, `ChatMember`, `WebhookConfig`, `WebhookInfo`, `CallbackAnswer`, `WebhookOption`, `WithMaxBodyBytes`, `VerifySecretToken`, `ParseUpdate`, `SecretTokenHeader` and the new error sentinels. `Client` gains `SetWebhook`, `DeleteWebhook`, `GetWebhookInfo` and `AnswerCallbackQuery` through the core.

Requires core `telegram` v0.2.0 (the `require` line is raised when the core is tagged). No existing API changed.

## v0.1.0

Initial release.
