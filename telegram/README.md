# telegram

[Telegram Bot API](https://core.telegram.org/bots/api) client for Go. Standard library only, no framework needed.
Part of OzSuite for Go. It is the Go counterpart of the `laravel-telegram` Rust crate.

For Laravel Go notifications use the adapter module, see [laravelgo/telegram](../laravelgo/telegram).
This is a community package, not an official Laravel package.

## Install

```shell
go get github.com/ozkanozcan/ozsuite-go/telegram
```

Requires Go 1.24 or newer.

## Usage

```go
client, err := telegram.New(telegram.DefaultConfig(os.Getenv("TELEGRAM_BOT_TOKEN")))
if err != nil {
	return err // wraps telegram.ErrInvalidConfig
}

// Text with a parse mode and inline buttons. The chat is an id, a negative group id or @channelname.
sent, err := client.SendMessage(ctx, "@mychannel",
	telegram.NewMessage("<b>Build finished</b>").
		HTML().
		WithButton("Open build", "https://example.com/builds/7").
		WithCallbackButton("Acknowledge", "ack:7").
		WithButtonRow(telegram.CallbackButton("Yes", "y"), telegram.CallbackButton("No", "n")).
		WithDisablePreview(true).
		WithSilent(true))
fmt.Println(sent.MessageID)

client.SendText(ctx, "-1001234567", "Plain text, configured defaults apply")

// Photos and documents by URL or file_id, with extra Bot API parameters.
client.SendPhoto(ctx, "42", "https://example.com/photo.jpg")
client.SendPhotoWith(ctx, "42", "AgACAgIAAxkBAAI...", map[string]any{"caption": "Look", "parse_mode": "HTML"})
client.SendDocument(ctx, "42", "https://example.com/report.pdf")

me, err := client.GetMe(ctx) // me.Username, me.ID, me.FirstName

// Any other Bot API method. The result field is returned as raw JSON.
raw, err := client.Request(ctx, "getChat", map[string]any{"chat_id": 42})

// Pick the recipient like the notification channel: message To, then route, then Config.ChatID.
client.Deliver(ctx, "@route", telegram.NewMessage("hello"))
```

Requests are `POST <server>/bot<TOKEN>/<method>` with a JSON body, the same as the Rust crate. Numeric chat ids
(including negative group ids) are sent as JSON numbers, `@channelname` as a string.

### Config and options

| Field | Meaning |
| --- | --- |
| `Token` | Required. Redacted from `fmt` output, never logged, removed from errors. |
| `ChatID` | Default recipient for `Deliver`. |
| `ParseMode` | Default parse mode for messages that set none: `ParseModeHTML`, `ParseModeMarkdown`, `ParseModeMarkdownV2`. Empty means none. |
| `DisablePreview`, `DisableNotification` | Defaults for messages that do not set them. An explicit `WithDisablePreview(false)` or `WithSilent(false)` wins. |
| `RetryTimes`, `RetrySleep` | Retries on HTTP 429, and the wait when Telegram sends no `retry_after`. |
| `Timeout`, `ConnectTimeout`, `Proxy` | Settings of the default HTTP client (30s, 10s, none). |

The zero `Config` (besides `Token`) means no defaults and no retries. `DefaultConfig(token)` gives the Rust crate's
defaults: HTML, 3 retries, 1s wait.

`New(cfg, opts...)` options: `WithHTTPClient(*http.Client)`, `WithBaseURL(string)` for proxies, a local Bot API server
and tests (the server root, with or without a trailing slash or the legacy `/bot` suffix, empty means
`https://api.telegram.org`), `WithLogger(*slog.Logger)` for one debug line per message (texts are never logged).

`Message` is a plain struct that round-trips through JSON; `NewMessage` and the `With...`, `HTML`, `Markdown`,
`MarkdownV2` methods return modified copies. `Validate()` checks the text (1 to 4096 characters), the parse mode and
the buttons (text, and exactly one of URL or callback data). Media methods beyond photo and document are
reachable through `Request`. Receiving updates through a webhook is covered below.

## Webhooks

Since v0.2.0 the module can receive updates through a webhook. Register the URL once, then serve it with an
`http.Handler`:

```go
// One time: tell Telegram where to post updates. The secret is 1 to 256 characters of A-Z a-z 0-9 _ -.
err := client.SetWebhook(ctx, telegram.WebhookConfig{
	URL:            "https://example.com/telegram/webhook",
	SecretToken:    os.Getenv("TELEGRAM_WEBHOOK_SECRET"),
	AllowedUpdates: []string{"message", "callback_query"},
})
info, err := client.GetWebhookInfo(ctx) // info.PendingUpdateCount, info.LastErrorMessage
err = client.DeleteWebhook(ctx, false)  // true also drops pending updates

// Serve it. The handler checks the secret header, parses the update and calls your function.
http.Handle("POST /telegram/webhook", telegram.NewWebhookHandler(os.Getenv("TELEGRAM_WEBHOOK_SECRET"),
	func(ctx context.Context, u telegram.Update) error {
		switch u.Kind() {
		case telegram.UpdateMessage:
			chat, _ := u.ChatID()
			_, err := client.SendText(ctx, strconv.FormatInt(chat, 10), "You said: "+u.Message.Text)
			return err
		case telegram.UpdateCallbackQuery:
			return client.AnswerCallbackQuery(ctx, telegram.CallbackAnswer{CallbackQueryID: u.CallbackQuery.ID, Text: "Done"})
		}
		return nil // ignore other kinds
	}))
```

The handler answers `405` to anything but POST, `401` when the `X-Telegram-Bot-Api-Secret-Token` header is missing or
wrong, `413` for a body over 1 MiB (`WithMaxBodyBytes` changes it), `400` for a body that is not an update, `500` when
your function returns an error (Telegram then redelivers the update, so make the function idempotent, `Update.UpdateID`
is unique) and `200` otherwise. Your function gets the request context.

**A secret is required.** `VerifySecretToken(r, secret)` compares the header in constant time and returns
`ErrMissingSecret` for an empty secret instead of skipping the check, because an unverified endpoint accepts forged
updates from anyone who knows its URL. `NewWebhookHandler` with an empty secret answers every request `500` and never
calls your function. `ErrInvalidSecretToken` is the wrong or missing header.

`ParseUpdate(io.Reader)` decodes an update on its own (at most 1 MiB, unknown fields ignored). `Update` has the optional
fields `Message`, `EditedMessage`, `ChannelPost`, `EditedChannelPost`, `CallbackQuery` and `MyChatMember`; `Kind()`
says which is set and `ChatID()` returns its chat. `IncomingMessage` is the received message (the name `Message` is
the outgoing one), with `User`, `Chat`, `MessageEntity`, `PhotoSize`, `Document`, `CallbackQuery`,
`ChatMemberUpdated` and `ChatMember` beside it. Telegram only posts to HTTPS URLs on ports 443, 80, 88 and 8443.

## Errors

Every method that talks to the network takes a `context.Context` first. The retry wait on HTTP 429 ends when the
context is done.

- Telegram refusals are `*APIError` with `Method`, `Code` (Telegram's `error_code`, or the HTTP status when it sent
  none), `Description`, `HTTPStatus`, `RetryAfter` (`parameters.retry_after`) and `MigrateToChatID`, plus
  `IsRateLimit()`, `IsBotBlocked()` (403) and `IsBadRequest()` (400).
- Match errors with `errors.Is`: a category sentinel (`ErrBadRequest`, `ErrUnauthorized`, `ErrForbidden`, `ErrNotFound`,
  `ErrRateLimited`, `ErrServer`) or an exact code, `errors.Is(err, &telegram.APIError{Code: 403})`.
- Local problems wrap exported sentinels: `ErrInvalidConfig` (also `ErrMissingToken`, `ErrInvalidParseMode`),
  `ErrMissingChatID`, `ErrEmptyMessage`, `ErrMessageTooLong`, `ErrInvalidButton`, `ErrMissingMedia`, `ErrMissingMethod`,
  and for webhooks `ErrMissingSecret`, `ErrInvalidSecretToken`, `ErrInvalidSecret`, `ErrMissingWebhookURL`,
  `ErrMissingCallbackID`, `ErrInvalidUpdate`, `ErrBodyTooLarge`.
- `Permanent() bool` is on `*APIError` and on every local error. It is true for client errors that cannot succeed on
  retry (400, 401, 403, 404, 409 and so on) and local validation errors. It is false for 429 (rate limit, wait
  `RetryAfter`), 5xx and transport failures. Laravel Go's queue reads it to stop retrying.
- Transport failures are plain wrapped errors. The request URL contains the bot token, so it is stripped from them.

## Testing

Tests use `httptest` fake servers and never call Telegram. Point your own tests at one with
`telegram.WithBaseURL(server.URL)`.

## Support and custom work

This package is built and maintained by [Özkan Özcan](https://ozkanozcan.com). See it running in the
[live demo](https://godemo.ozkanozcan.com).

Need a fix sooner, a custom feature, a port of another Laravel package, or a project moved to Laravel Go?
[Hire me](https://ozkanozcan.com/laravel-rust/?utm_source=github&utm_medium=readme&utm_campaign=ozsuite-go-telegram): I reply within one working day.

## License

MIT.
