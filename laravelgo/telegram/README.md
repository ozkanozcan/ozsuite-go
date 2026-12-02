# laravelgo/telegram

Telegram Bot notifications for [Laravel Go](https://laravel.com/go). A thin adapter over the framework-independent
[telegram](../../telegram) core module. Part of OzSuite for Go.

This is a community package, not an official Laravel package. Laravel Go is pre-1.0, so its API may change; all
framework code lives in this module, the core does not depend on it.

## Install

```shell
go get github.com/ozkanozcan/ozsuite-go/laravelgo/telegram
```

Requires Go 1.27 and Laravel Go v0.1.0. List the package in `bootstrap/app.go`:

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
`URLButton`, `CallbackButton` and the error sentinels. See the core README for the full client API.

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

## License

MIT.
