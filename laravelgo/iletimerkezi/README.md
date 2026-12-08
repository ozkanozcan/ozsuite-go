# laravelgo/iletimerkezi

[İleti Merkezi](https://www.iletimerkezi.com) SMS notifications for [Laravel Go](https://laravel.com/go). A thin
adapter over the framework-independent [iletimerkezi](../../iletimerkezi) core module. Part of OzSuite for Go.

This is a community package, not an official Laravel package. Laravel Go is pre-1.0, so its API may change; all
framework code lives in this module, the core does not depend on it.

## Install

```shell
go get github.com/ozkanozcan/ozsuite-go/laravelgo/iletimerkezi
```

Requires Go 1.27 and Laravel Go v0.1.0 or newer; tested with v0.3.0. List the package in `bootstrap/app.go`:

```go
import (
	laravel "go.laravel.com"

	"github.com/ozkanozcan/ozsuite-go/laravelgo/iletimerkezi"
)

func Options() laravel.Options {
	return laravel.Options{
		Packages: []laravel.Package{iletimerkezi.New()},
	}
}
```

`iletimerkezi.New` accepts functions that change the settings after they are read from the environment:

```go
iletimerkezi.New(func(cfg *iletimerkezi.Config) { cfg.Sender = "OTHERBRAND" })
```

## Configuration

Enable API access in the İleti Merkezi panel (Settings, Security, Access Permissions), create an API key and put the
settings in `.env` (see [.env.example](.env.example)). `Register` returns an error, so the application refuses to
start, when `ILETIMERKEZI_KEY` or `ILETIMERKEZI_HASH` is missing or a value is invalid.

| Variable | Default | Meaning |
| --- | --- | --- |
| `ILETIMERKEZI_KEY` | none | API key. Required. Never logged. |
| `ILETIMERKEZI_HASH` | none | API hash. Required. Never logged. |
| `ILETIMERKEZI_SENDER` | none | Approved sender, at most 11 characters, no Turkish characters. Required to send unless set per message. |
| `ILETIMERKEZI_IYS` | `true` | Check messages against IYS. Commercial messages must be checked by law. |
| `ILETIMERKEZI_IYS_LIST` | `BIREYSEL` | IYS list: `BIREYSEL` or `TACIR`. |
| `ILETIMERKEZI_API_URL` | `https://api.iletimerkezi.com` | API base URL, for proxies and tests. Also `Config.BaseURL`. |
| `ILETIMERKEZI_TIMEOUT` | `30` | Request timeout in seconds. |
| `ILETIMERKEZI_CONNECT_TIMEOUT` | `10` | Connect timeout in seconds. |
| `ILETIMERKEZI_PROXY` | none | Proxy URL. |
| `ILETIMERKEZI_LOGGING` | `false` | One debug log line per send (texts are never logged). |

Set `ILETIMERKEZI_IYS=false` for non-commercial messages such as one-time codes, or per message with
`Options.IYS`. The IYS brand code is set in the İleti Merkezi panel, not in the request.

## Notifications

The notifiable implements `iletimerkezi.Notifiable`, and a notification adds an `iletimerkezi.Message` to its `Channels`:

```go
// models/user.go
func (u User) IletiMerkeziNumber() string { return u.Phone } // 0532 123 45 67, +90 532..., 532... all work

// notifications/order_shipped.go
func (n OrderShipped) Messages(user *models.User) (notification.Messages, error) {
	return notification.Messages{
		Channels: []any{
			iletimerkezi.Message{Text: n.Number + " numarali siparisiniz yola cikti."},
			// iletimerkezi.Message{Text: "...", To: "05441234567", Options: iletimerkezi.Options{
			//	Sender: "OTHERBRAND", IYS: iletimerkezi.Bool(false), SendAt: time.Date(2026, 12, 24, 9, 30, 0, 0, istanbul),
			// }},
		},
	}, nil
}

err := notification.Send(ctx, OrderShipped{Number: "A-1042"}, &user)
```

The channel is named `iletimerkezi`. An empty `IletiMerkeziNumber()` skips SMS for that user, and a message's own `To`
wins over the notifiable's number. `iletimerkezi.Message` has `Validate()` (non-empty text, known IYS list), so a bad
message fails where the notification is built, and it round-trips through JSON, so it can be queued.

## Using the client directly

```go
client := iletimerkezi.From(ctx) // panics when the package is not installed, like laravel.ServicesOf

receipt, err := client.Send(ctx, iletimerkezi.Message{To: "5321234567", Text: "Merhaba"})
client.SendMany(ctx, numbers, iletimerkezi.Message{Text: "Kampanya"})
client.SendBulk(ctx, entries, iletimerkezi.Options{})
client.Cancel(ctx, receipt.OrderID)
balance, err := client.Balance(ctx)
senders, err := client.Senders(ctx)
```

The adapter re-exports `Client`, `Message`, `Options`, `Entry`, `IYSList`, `SendReceipt`, `Balance`, `APIError`, `Bool`
and the error sentinels. For the `Code*` status code constants and `Describe` import the core module.

## Error handling

İleti Merkezi refusals are `*iletimerkezi.APIError` values. Match them with `errors.Is(err, iletimerkezi.ErrAuth)` (also
`ErrInsufficientBalance`, `ErrInvalidSender`, `ErrDuplicate`, `ErrInvalidRecipient`, `ErrIYS`, `ErrOrderNotFound`,
`ErrInvalidRequest`, `ErrUnavailable`) or with `errors.Is(err, &iletimerkezi.APIError{Code: "401"})`. Errors have
`Permanent() bool`: true for codes that cannot succeed on retry (authentication, invalid sender, recipients, IYS
settings, duplicates, malformed requests) and for local validation errors, false for insufficient balance, 503,
unknown codes and transport failures. Laravel Go's queue stops retrying a queued notification when it is true. See the
core README for the full list.

## Testing

Tests run the real package against an `httptest` server through `laraveltest`:

```go
fake := httptest.NewServer(...) // answers {"response":{"status":{"code":"200"}}}
client := laraveltest.New(t,
	laravel.Options{Packages: []laravel.Package{iletimerkezi.New()}},
	laraveltest.Env(map[string]string{
		"ILETIMERKEZI_KEY": "k", "ILETIMERKEZI_HASH": "h", "ILETIMERKEZI_SENDER": "S", "ILETIMERKEZI_API_URL": fake.URL,
	}),
)
notification.Send(client.Context(), OrderShipped{...}, &user)
```

To assert on notifications without any HTTP, install `notificationtest.New(client)`.

## License

MIT.
