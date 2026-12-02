# Changelog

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
