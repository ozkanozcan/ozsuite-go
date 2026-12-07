# Changelog

## v0.2.1

Additive; the defaults of every existing method and of the webhook handler are unchanged.

### Added
- `Client.RequestRaw(ctx, method, params)` returns the whole Bot API answer as `*APIResponse` (`OK`, `Result`, `Description`, `ErrorCode`, `Parameters`, `Extra`, and the HTTP `Status`, which is not written to JSON) instead of only `result`. An `ok: false` answer is `(response, nil)`; `APIResponse.Err()` turns it into the `*APIError` that `Request` returns and `APIResponse.RetryAfter()` reads `parameters.retry_after`. Errors are limited to a missing token, a transport failure and an HTTP answer that is not an envelope (an `*APIError` with the HTTP status). HTTP 429 follows the configured retries, and the last answer is returned when they run out. The bot token is removed from `Description` and from errors. `APIResponse` marshals back to the Telegram envelope. `ResponseParameters` is the type of `Parameters`.
- Webhook answer options for `NewWebhookHandler`, all off by default: `WithInvalidSecretStatus` (400 to 599, default 401), `WithInvalidSecretJSON`, `WithOKJSON`, `WithAcknowledgeFailures` (answer 200 once the secret is right: a failing function, an oversize body and a body that is not an update are logged and not retried; a panic is not caught) and `WithWebhookLogger` (default `slog.Default`; logs never contain the body, the secret, a wrong secret or the bot token).

### Changed
- `Request` and `RequestRaw` share one code path. `Request` behaves as before, except that a `Client` without a token now fails with `ErrMissingToken` instead of sending a request.

The secret token was already checked before the body was read; a test now pins it.

## v0.2.0

### Added
- Webhook support. Client methods `SetWebhook` (with `WebhookConfig`), `DeleteWebhook` and `GetWebhookInfo` (returns `WebhookInfo`).
- `NewWebhookHandler`, an `http.Handler` that allows POST only, verifies the secret token, parses the update and calls your function (500 on error so Telegram retries). Option `WithMaxBodyBytes`.
- `VerifySecretToken`, a constant-time check of the `X-Telegram-Bot-Api-Secret-Token` header. An empty secret is refused with `ErrMissingSecret`.
- `ParseUpdate` with a body size limit, and the types `Update`, `IncomingMessage`, `User`, `Chat`, `MessageEntity`, `PhotoSize`, `Document`, `CallbackQuery`, `ChatMemberUpdated` and `ChatMember`. Helpers `Update.Kind` (`UpdateKind`) and `Update.ChatID`.
- `AnswerCallbackQuery` (with `CallbackAnswer`) for inline callback buttons.
- Sentinel errors `ErrMissingSecret`, `ErrInvalidSecretToken`, `ErrInvalidSecret`, `ErrMissingWebhookURL`, `ErrMissingCallbackID`, `ErrInvalidUpdate` and `ErrBodyTooLarge`.

No existing API changed.

## v0.1.0

Initial release.
