# laravelgo/telegram

Telegram Bot notifications for [Laravel Go](https://laravel.com/go). A thin adapter over the framework-independent
[telegram](../../telegram) core module. Part of OzSuite for Go.

This is a community package, not an official Laravel package. Laravel Go is pre-1.0, so its API may change; all
framework code lives in this module, the core does not depend on it.

## Install

```shell
go get github.com/ozkanozcan/ozsuite-go/laravelgo/telegram
```

Requires Go 1.27 and Laravel Go v0.1.0 or newer; tested with v0.3.0. List the package in `bootstrap/app.go`:

```go
import (
	laravel "go.laravel.com"

	"github.com/ozkanozcan/ozsuite-go/laravelgo/telegram"
)

func Options() laravel.Options {
	return laravel.Options{
		Packages: []laravel.Package{telegram.New()},
	}
}
```

`telegram.New` accepts functions that change the settings after they are read from the environment:

```go
telegram.New(func(cfg *telegram.Config) { cfg.DisableNotification = true })
```

## Configuration

Put the settings in `.env` (see [.env.example](.env.example)), the same names as the Rust crate. `Register` returns an
error, so the application refuses to start, when `TELEGRAM_BOT_TOKEN` is missing or a setting is invalid.

| Variable | Default | Meaning |
| --- | --- | --- |
| `TELEGRAM_BOT_TOKEN` | none | Bot token from @BotFather. Required. Never logged. |
| `TELEGRAM_CHAT_ID` | none | Default recipient: chat id or `@channelname`. |
| `TELEGRAM_PARSE_MODE` | `HTML` | `HTML`, `Markdown` or `MarkdownV2`. |
| `TELEGRAM_DISABLE_PREVIEW` | `false` | Disable link previews by default. |
| `TELEGRAM_DISABLE_NOTIFICATION` | `false` | Send silently by default. |
| `TELEGRAM_API_URL` | `https://api.telegram.org/bot` | API base URL, without the token. Also `Config.BaseURL`. |
| `TELEGRAM_TIMEOUT` | `30` | Request timeout in seconds. |
| `TELEGRAM_CONNECT_TIMEOUT` | `10` | Connect timeout in seconds. |
| `TELEGRAM_RETRY_TIMES` | `3` | Retries on HTTP 429. |
| `TELEGRAM_RETRY_SLEEP_MS` | `1000` | Wait between retries when Telegram sends no `retry_after`. |
| `TELEGRAM_PROXY` | none | Proxy URL. |
| `TELEGRAM_LOGGING` | `false` | One debug log line per message (texts are never logged). |
| `TELEGRAM_WEBHOOK_SECRET` | none | Secret token for incoming webhook updates (1 to 256 characters of `A-Za-z0-9_-`). Required to use `telegram.Webhook`. Also `Config.WebhookSecret`. |

## Notifications

The notifiable implements `telegram.Notifiable`, and a notification adds a `telegram.Message` to its `Channels`:

```go
// models/user.go
// A string, so numeric ids, negative group ids ("-1001234567") and @channelname all fit.
func (u User) TelegramChatID() string { return u.TelegramChat }

// notifications/invoice_paid.go
func (n InvoicePaid) Messages(user *models.User) (notification.Messages, error) {
	return notification.Messages{
		Channels: []any{
			telegram.NewMessage(fmt.Sprintf("<b>Invoice #%d</b> is paid, %s.", n.ID, user.Name)).
				WithButton("View invoice", "https://example.com/invoices"),
		},
	}, nil
}

err := notification.Send(ctx, InvoicePaid{ID: 7}, &user)
```

The channel is named `telegram`. The chat is chosen in this order, like the Rust crate: the message's own
`WithTo(chat)`, then the notifiable's `TelegramChatID()`, then `TELEGRAM_CHAT_ID`. An empty `TelegramChatID()` skips
Telegram for that user (Laravel Go skips a channel with an empty route). Return `telegram.DefaultRoute` to mean "use
`TELEGRAM_CHAT_ID`". `telegram.Message` has `Validate()` (non-empty text up to 4096 characters, known parse mode, well
formed buttons), so a bad message fails where the notification is built, and it round-trips through JSON, so it can be
queued.

## Using the client directly

```go
client := telegram.From(ctx) // panics when the package is not installed, like laravel.ServicesOf

sent, err := client.SendMessage(ctx, "-1001234567", telegram.NewMessage("Build finished").HTML())
client.SendText(ctx, "@mychannel", "Hello")
client.SendPhoto(ctx, "42", "https://example.com/photo.jpg")
client.SendDocument(ctx, "42", "BQACAgIAAxkBAAI...")
me, err := client.GetMe(ctx)
raw, err := client.Request(ctx, "getChat", map[string]any{"chat_id": 42})
```

The adapter re-exports `Client`, `Message`, `Button`, `ParseMode`, `SentMessage`, `BotInfo`, `APIError`, `NewMessage`,
`URLButton`, `CallbackButton`, the error sentinels and, for webhooks, `Update`, `UpdateKind` (and the `Update...` kinds),
`IncomingMessage`, `User`, `Chat`, `MessageEntity`, `PhotoSize`, `Document`, `CallbackQuery`, `ChatMemberUpdated`,
`ChatMember`, `WebhookConfig`, `WebhookInfo`, `CallbackAnswer`, `WebhookOption`, `WithMaxBodyBytes`,
`VerifySecretToken`, `ParseUpdate`, `SecretTokenHeader`, the webhook answer options (`WithInvalidSecretStatus`,
`WithInvalidSecretJSON`, `WithOKJSON`, `WithAcknowledgeFailures`, `WithWebhookLogger`) and, for `Client.RequestRaw`,
`APIResponse` and `ResponseParameters`. See the core README for the full client API.

`telegram.From(ctx).RequestRaw(ctx, method, params)` (v0.2.1) returns the whole Bot API answer (`ok`, `result`,
`description`, `error_code`, `parameters`, the HTTP status) as `*telegram.APIResponse`; `resp.Err()` turns `ok: false`
into the `*telegram.APIError` that `Request` returns. See "The whole answer" in the core README.

## Webhooks

Since v0.2.0 your application can receive updates (messages, callback button presses, membership changes) through a
Telegram webhook. Set `TELEGRAM_WEBHOOK_SECRET` in `.env` to a random string such as the output of
`openssl rand -hex 32`, and register `telegram.Webhook` as a route. The package never registers a route itself.

```go
// routes/api.go - answers at /api/telegram/webhook, stateless, no CSRF check.
func API(route *routing.Router, cfg *config.Config) {
	route.Post("/telegram/webhook", telegram.Webhook(bot.HandleUpdate))
}

// bot/bot.go
func HandleUpdate(ctx context.Context, u telegram.Update) error {
	client := telegram.From(ctx)

	switch u.Kind() {
	case telegram.UpdateMessage:
		chat, _ := u.ChatID()
		_, err := client.SendText(ctx, strconv.FormatInt(chat, 10), "You said: "+u.Message.Text)
		return err
	case telegram.UpdateCallbackQuery:
		return client.AnswerCallbackQuery(ctx, telegram.CallbackAnswer{CallbackQueryID: u.CallbackQuery.ID, Text: "Done"})
	}

	return nil // other kinds are acknowledged and ignored
}
```

Then tell Telegram the URL once (for example from a console command), with the same secret:

```go
err := telegram.From(ctx).SetWebhook(ctx, telegram.WebhookConfig{
	URL:         "https://example.com/api/telegram/webhook",
	SecretToken: pkg.WebhookSecret(), // pkg is your *telegram.Package, or read TELEGRAM_WEBHOOK_SECRET again
})
```

`GetWebhookInfo` shows pending updates and the last delivery error, `DeleteWebhook(ctx, dropPending)` removes the webhook.

`telegram.Webhook(fn, opts...)` returns a `func(r *web.Request) *web.Response`. It answers `405` to anything but POST,
`401` when the `X-Telegram-Bot-Api-Secret-Token` header is missing or wrong (compared in constant time), `413` for a
body over 1 MiB (`telegram.WithMaxBodyBytes(n)`), `400` for a body that is not an update, `500` when your function
returns an error, and `200` otherwise. A `500` makes Telegram deliver the same update again, so keep the function
idempotent (`u.UpdateID` is unique) and return an error only for failures worth retrying; slow work belongs on a queue.
Your function gets the request context, so `telegram.From(ctx)` and the other services work inside it.

### Changing the answers

`Webhook` takes the core module's options, all off by default: `telegram.WithInvalidSecretStatus(403)` (400 to 599,
instead of `401`), `telegram.WithInvalidSecretJSON(map[string]string{"message": "Forbidden"})` (that refusal as JSON),
`telegram.WithOKJSON(map[string]bool{"ok": true})` (a JSON body for `200`), `telegram.WithAcknowledgeFailures()` (once
the secret is right, answer `200` whatever happens next: a failing function, an oversize body and an invalid update are
logged and not retried by Telegram; a panic is not recovered) and `telegram.WithWebhookLogger(logger)` (default
`slog.Default`; logs never contain the body, the secret or the bot token). `405` and the unconfigured-secret `500` never change.

```go
route.Post("/telegram/webhook", telegram.Webhook(bot.HandleUpdate,
	telegram.WithInvalidSecretStatus(http.StatusForbidden),
	telegram.WithAcknowledgeFailures(),
	telegram.WithOKJSON(map[string]bool{"ok": true})))
```

**Check the secret before the body.** Laravel Go reads and parses a JSON body before a route function runs, so on a
`route.Post` route a body that is not JSON gets the framework's `400` before the secret is looked at, which tells a
caller without the secret that its body was the problem. To check the secret first, mount `telegram.WebhookHandler`
(the same handler as an `http.Handler`) with `route.Handle`, which the framework leaves unparsed:

```go
route.Handle("POST /telegram/webhook", telegram.WebhookHandler(bot.HandleUpdate, telegram.WithAcknowledgeFailures()))
```

**The secret is required.** Without `TELEGRAM_WEBHOOK_SECRET` every request gets `500` and your function never runs:
the handler refuses to accept unverified updates. A malformed secret stops the application from booting.

CSRF: Telegram is not a browser and cannot send a CSRF token. Routes in `routes/api.go` and in `Bare` routes
(`laravel.Routes{Bare: ...}`, for a path outside `/api`) have no CSRF check, which is what Laravel Go's docs recommend for
webhooks. If you must use `routes/web.go`, exclude the path with `route.Post(...).Without(middleware.ValidateCSRFToken{})`.
Telegram posts only to HTTPS URLs on ports 443, 80, 88 or 8443.

## Error handling

Telegram refusals are `*telegram.APIError` values with `Code`, `Description` and `RetryAfter`. Match them with
`errors.Is(err, telegram.ErrForbidden)` (also `ErrBadRequest`, `ErrUnauthorized`, `ErrNotFound`, `ErrRateLimited`,
`ErrServer`) or `errors.Is(err, &telegram.APIError{Code: 403})`. Errors have `Permanent() bool`: true for client errors
that cannot succeed on retry (bad request, bot blocked, bad token) and for local validation errors, false for 429,
5xx and transport failures. Laravel Go's queue stops retrying a queued notification when it is true. HTTP 429 answers are
already retried inside the client (`TELEGRAM_RETRY_TIMES`); if they still fail, `RetryAfter` says how long Telegram wants
you to wait.

## Testing

Tests run the real package against an `httptest` server through `laraveltest`:

```go
fake := httptest.NewServer(...) // answers {"ok":true,"result":{"message_id":1}}
client := laraveltest.New(t,
	laravel.Options{Packages: []laravel.Package{telegram.New()}},
	laraveltest.Env(map[string]string{
		"TELEGRAM_BOT_TOKEN": "123456:test", "TELEGRAM_API_URL": fake.URL,
	}),
)
notification.Send(client.Context(), InvoicePaid{...}, &user)
```

To assert on notifications without any HTTP, install `notificationtest.New(client)`.

Webhook routes are tested by posting to them with the secret header:

```go
app := laraveltest.New(t, laravel.Options{
	Packages: []laravel.Package{telegram.New()},
	Routes:   laravel.Routes{API: routes.API},
}, laraveltest.Env(map[string]string{"TELEGRAM_BOT_TOKEN": "123456:test", "TELEGRAM_WEBHOOK_SECRET": "test-secret"}))

app.WithHeader(telegram.SecretTokenHeader, "test-secret").
	PostBody("/api/telegram/webhook", "application/json", []byte(`{"update_id":1,"message":{"message_id":1,"chat":{"id":5,"type":"private"},"date":1,"text":"hi"}}`)).
	AssertOK()
```

## License

MIT.
