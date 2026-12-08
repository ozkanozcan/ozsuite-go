# laravelgo/whatsapp

WhatsApp Business Cloud API notifications for [Laravel Go](https://laravel.com/go). A thin adapter over the
framework-independent [whatsapp](../../whatsapp) core module. Part of OzSuite for Go.

This is a community package, not an official Laravel package. Laravel Go is pre-1.0, so its API may change; all
framework code lives in this module, the core does not depend on it.

## Install

```shell
go get github.com/ozkanozcan/ozsuite-go/laravelgo/whatsapp
```

Requires Go 1.27 and Laravel Go v0.1.0 or newer; tested with v0.3.0. List the package in `bootstrap/app.go`:

```go
import (
	laravel "go.laravel.com"

	"github.com/ozkanozcan/ozsuite-go/laravelgo/whatsapp"
)

func Options() laravel.Options {
	return laravel.Options{
		Packages: []laravel.Package{whatsapp.New()},
	}
}
```

`whatsapp.New` accepts functions that change the settings after they are read from the environment:

```go
whatsapp.New(func(cfg *whatsapp.Config) { cfg.To = "+905550000000" })
```

## Configuration

Put the settings in `.env` (see [.env.example](.env.example)). `Register` returns an error, so the application
refuses to start, when `WHATSAPP_ACCESS_TOKEN` or `WHATSAPP_PHONE_NUMBER_ID` is missing.

| Variable | Default | Meaning |
| --- | --- | --- |
| `WHATSAPP_PHONE_NUMBER_ID` | none | Phone Number ID from Meta (WhatsApp > API Setup), not the number itself. Required. |
| `WHATSAPP_ACCESS_TOKEN` | none | System User or temporary token. Required. Never logged. |
| `WHATSAPP_TO` | none | Default recipient, E.164 (`+905551234567`). |
| `WHATSAPP_API_URL` | `https://graph.facebook.com/v27.0` | Graph API base URL including the version, for proxies, newer versions and tests. Also `Config.BaseURL`. |
| `WHATSAPP_TIMEOUT` | `30` | Request timeout in seconds. |
| `WHATSAPP_CONNECT_TIMEOUT` | `10` | Connect timeout in seconds. |
| `WHATSAPP_RETRY_TIMES` | `3` | Retries when rate limited. `0` disables retries. |
| `WHATSAPP_RETRY_SLEEP_MS` | `1000` | Wait between retries, milliseconds. |
| `WHATSAPP_PROXY` | none | Proxy URL. |
| `WHATSAPP_LOGGING` | `false` | One debug log line per send (texts are never logged). |
| `WHATSAPP_VERIFY_TOKEN` | none | The verify token you typed in the Meta app dashboard, for the webhook handshake. Never logged. |
| `WHATSAPP_APP_SECRET` | none | The Meta app secret that signs webhook notifications. Never logged. |

## Notifications

The notifiable implements `whatsapp.Notifiable`, and a notification adds a `whatsapp.Message` to its `Channels`:

```go
// models/user.go
func (u User) WhatsAppNumber() string { return u.Phone } // E.164, for example +905551234567

// notifications/order_shipped.go
func (n OrderShipped) Messages(user *models.User) (notification.Messages, error) {
	return notification.Messages{
		Channels: []any{
			// Free-form text: only within 24 hours after the customer last wrote.
			whatsapp.Message{Text: "*Order shipped!*\nOrder: #" + n.Number},
			// An approved template works at any time:
			// whatsapp.NewTemplateMessage("order_shipped", "tr", whatsapp.BodyComponent(n.Number)),
		},
	}, nil
}

err := notification.Send(ctx, OrderShipped{Number: "A-1042"}, &user)
```

The channel is named `whatsapp`. An empty `WhatsAppNumber()` skips WhatsApp for that user, and a message's own `To`
wins over the notifiable's number. `whatsapp.Message` has `Validate()` (text or template, 4,096 character limit, template
name and language), so a bad message fails where the notification is built, and it round-trips through JSON, so it can
be queued. Link previews are on by default; set `NoPreview: true` to turn them off.

## Using the client directly

```go
client := whatsapp.From(ctx) // panics when the package is not installed, like laravel.ServicesOf

receipt, err := client.SendText(ctx, "+905551234567", "Hello World!") // receipt.MessageID
client.SendTemplate(ctx, to, "hello_world", "en_US")
client.SendImage(ctx, to, "https://example.com/photo.jpg", "Caption")
client.SendDocument(ctx, to, "https://example.com/r.pdf", "Report", "report.pdf")
client.SendAudio(ctx, to, "https://example.com/voice.mp3")
client.SendVideo(ctx, to, "https://example.com/clip.mp4", "")
```

Media must be on a public HTTPS URL. The adapter re-exports `Client`, `Message`, `Template`, `Component`,
`SendReceipt`, `APIError`, `NewTextMessage`, `NewTemplateMessage`, `BodyComponent` and the error sentinels. For other
core symbols import the core module.

## Webhooks

Meta posts inbound messages and delivery statuses to a URL you register in the app dashboard (WhatsApp >
Configuration), after a GET handshake with your verify token. The adapter gives you two handlers that use
`WHATSAPP_VERIFY_TOKEN` and `WHATSAPP_APP_SECRET` from the installed package. It never registers routes for you.

Register them in `routes/api.go`. Webhooks come from Meta's servers, not a browser, and routes in `routes/api.go` have no
session or CSRF check (the signature is the authentication). The URL is then `https://your-app/api/whatsapp/webhook`:

```go
// routes/api.go
func API(api *routing.Router, cfg *config.Config) {
	api.Get("/whatsapp/webhook", whatsapp.WebhookVerify())
	api.Post("/whatsapp/webhook", whatsapp.WebhookReceive(handleWhatsApp))
}

func handleWhatsApp(ctx context.Context, w whatsapp.Webhook) error {
	for _, m := range w.Messages() {
		slog.InfoContext(ctx, "whatsapp message", "from", m.From, "name", m.ContactName, "type", m.Type)
		_ = whatsapp.From(ctx).MarkAsRead(ctx, m.ID)
	}
	for _, s := range w.Statuses() {
		if err := s.Err(); err != nil { // a failed status, as the same *whatsapp.APIError the send methods return
			slog.WarnContext(ctx, "whatsapp failed", "id", s.ID, "code", err.Code, "permanent", err.Permanent())
		}
	}

	return nil // an error answers 500, so Meta retries the notification
}
```

Under `Routes.Bare` (no prefix) you can serve it at any path instead, for example `/webhooks/whatsapp`.

- `WebhookVerify()` answers the handshake: 200 with the challenge, 403 for a wrong token, 400 for a malformed request.
- `WebhookReceive(fn)` reads the raw body, verifies `X-Hub-Signature-256` (401), parses it (400, 413 above 4 MiB) and
  calls `fn`; an error from `fn` answers 500 so Meta retries, otherwise 200. Both accept `whatsapp.WithMaxBodyBytes(n)`
  and `whatsapp.WithWebhookLogger(logger)`.
- An empty `WHATSAPP_VERIFY_TOKEN` or `WHATSAPP_APP_SECRET` answers 500, so a missing secret never lets a request through.
  Neither is required to start the application.
- Meta retries a notification that is not answered with 200 quickly, so keep `fn` short and queue slow work.

The function is named `WebhookReceive`, not `Webhook`, because `whatsapp.Webhook` is the re-exported notification type.
The adapter also re-exports `InboundMessage`, `StatusUpdate`, `WebhookMessage`, `WebhookStatus`, `WebhookError`, the
content types, `ParseWebhook`, `VerifySignature`, `VerifyChallenge`, the `Status*` constants and the new error
sentinels. `Client.MarkAsRead` comes with the re-exported `Client`. See the core README for the full webhook API.

## Error handling

Meta refusals are `*whatsapp.APIError` values with `Code`, `SubCode`, `Type`, `Description`, `FBTraceID` and
`HTTPStatus`. Match them with `errors.Is(err, whatsapp.ErrAuth)` (also `ErrRateLimited`, `ErrInvalidNumber`,
`ErrNotOnWhatsApp`, `ErrRecipientNotAllowed`, `ErrOutsideWindow`) or with `errors.Is(err, &whatsapp.APIError{Code: 131030})`.
Errors have `Permanent() bool`: true for codes that cannot succeed on retry (invalid token, invalid parameters,
undeliverable or not allowed recipient, closed 24-hour window, template errors) and for local validation errors, false
for rate limits, temporary Meta problems and transport failures. Laravel Go's queue stops retrying a queued
notification when it is true. Rate-limited answers (HTTP 429, 130429) are also retried inside the client, see
`WHATSAPP_RETRY_TIMES`. See the core README for the full list.

## Testing

To test a webhook, register the handlers in `Routes.API`, sign the body with your app secret
(`sha256=` + hex HMAC-SHA256) and post the raw bytes:

```go
client := laraveltest.New(t, laravel.Options{
	Packages: []laravel.Package{whatsapp.New()},
	Routes:   laravel.Routes{API: routes.API},
}, laraveltest.Env(map[string]string{"WHATSAPP_APP_SECRET": "s", /* ... */}))
client.WithHeader(whatsapp.SignatureHeader, signature).
	PostBody("/api/whatsapp/webhook", "application/json", body).AssertOK()
```

Tests of sending run the real package against an `httptest` server through `laraveltest`:

```go
fake := httptest.NewServer(...) // answers {"messages":[{"id":"wamid.1"}]}
client := laraveltest.New(t,
	laravel.Options{Packages: []laravel.Package{whatsapp.New()}},
	laraveltest.Env(map[string]string{
		"WHATSAPP_PHONE_NUMBER_ID": "1", "WHATSAPP_ACCESS_TOKEN": "t", "WHATSAPP_API_URL": fake.URL + "/v27.0",
	}),
)
notification.Send(client.Context(), OrderShipped{...}, &user)
```

To assert on notifications without any HTTP, install `notificationtest.New(client)`.

## License

MIT.
