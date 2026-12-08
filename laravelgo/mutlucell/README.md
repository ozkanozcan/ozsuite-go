# laravelgo/mutlucell

Mutlucell SMS notifications for [Laravel Go](https://laravel.com/go). A thin adapter over the framework-independent
[mutlucell](../../mutlucell) core module. Part of OzSuite for Go. Not affiliated with Mutlucell.

This is a community package, not an official Laravel package. Laravel Go is pre-1.0, so its API may change; all
framework code lives in this module, the core does not depend on it.

## Install

```shell
go get github.com/ozkanozcan/ozsuite-go/laravelgo/mutlucell
```

Requires Go 1.27 and Laravel Go v0.1.0 or newer; tested with v0.3.0. List the package in `bootstrap/app.go`:

```go
import (
	laravel "go.laravel.com"

	"github.com/ozkanozcan/ozsuite-go/laravelgo/mutlucell"
)

func Options() laravel.Options {
	return laravel.Options{
		Packages: []laravel.Package{mutlucell.New()},
	}
}
```

`mutlucell.New` accepts functions that change the settings after they are read from the environment:

```go
mutlucell.New(func(cfg *mutlucell.Config) { cfg.Originator = "OTHERBRAND" })
```

## Configuration

Put the settings in `.env` (see [.env.example](.env.example)). `Register` returns an error, so the application
refuses to start, when `MUTLUCELL_USERNAME` or `MUTLUCELL_PASSWORD` is missing or a setting is invalid.

| Variable | Default | Meaning |
| --- | --- | --- |
| `MUTLUCELL_USERNAME` | none | Account username (`ka`). Required. |
| `MUTLUCELL_PASSWORD` | none | Account password, or the API key (`pwd`). Required. Never logged. |
| `MUTLUCELL_ORIGINATOR` | none | Default sender name (`org`), at most 11 ASCII characters. |
| `MUTLUCELL_CHARSET` | `turkish` | `turkish` keeps Turkish characters, `default` converts them to English letters, `unicode` for other scripts. |
| `MUTLUCELL_APPEND_UNSUBSCRIBE_LINK` | `false` | Append Mutlucell's opt-out link (`addLinkToEnd`). |
| `MUTLUCELL_BRAND_CODE` | none | IYS brand code for commercial messages (`brandCode`). |
| `MUTLUCELL_API_URL` | `https://smsgw.mutlucell.com` | API base URL, for proxies and tests. Also `Config.BaseURL`. |
| `MUTLUCELL_TIMEOUT` | `30` | Request timeout in seconds. |
| `MUTLUCELL_CONNECT_TIMEOUT` | `10` | Connect timeout in seconds. |
| `MUTLUCELL_PROXY` | none | Proxy URL. |
| `MUTLUCELL_LOGGING` | `false` | One debug log line per send (texts and the password are never logged). |

## Notifications

The notifiable implements `mutlucell.Notifiable`, and a notification adds a `mutlucell.Message` to its `Channels`:

```go
// models/user.go
func (u User) MutlucellNumber() string { return u.Phone } // 0532 123 45 67, +90 532..., 532... all work

// notifications/order_shipped.go
func (n OrderShipped) Messages(user *models.User) (notification.Messages, error) {
	return notification.Messages{
		Channels: []any{
			mutlucell.Message{Text: n.Number + " numaralı siparişiniz yola çıktı."},
			// mutlucell.Message{Text: "...", To: "05441234567", Options: mutlucell.Options{Originator: "OTHERBRAND"}},
		},
	}, nil
}

err := notification.Send(ctx, OrderShipped{Number: "A-1042"}, &user)
```

The channel is named `mutlucell`. An empty `MutlucellNumber()` skips SMS for that user, and a message's own `To` wins
over the notifiable's number. `mutlucell.Message` has `Validate()` (non-empty text, known charset, valid originator),
so a bad message fails where the notification is built, and it round-trips through JSON, so it can be queued.

## Using the client directly

```go
client := mutlucell.From(ctx) // panics when the package is not installed, like laravel.ServicesOf

receipt, err := client.Send(ctx, mutlucell.Message{To: "5321234567", Text: "Merhaba"})
client.SendMany(ctx, numbers, mutlucell.Message{Text: "Kampanya"})
client.SendBulk(ctx, entries, mutlucell.Options{})
balance, err := client.Balance(ctx)
originators, err := client.Originators(ctx)
report, err := client.Report(ctx, receipt.ID)
refunded, err := client.Cancel(ctx, receipt.ID)
client.AddToBlacklist(ctx, []string{"05321234567"})
```

The adapter re-exports `Client`, `Message`, `Options`, `Entry`, `Charset`, `SendReceipt`, `Balance`, `DeliveryStatus`,
`BlacklistResult`, `APIError` and the error sentinels. For the `Code*` response code constants and `DescribeStatus`
import the core module.

## Error handling

Mutlucell refusals are `*mutlucell.APIError` values. Match them with `errors.Is(err, mutlucell.ErrAuth)` (also
`ErrOriginatorNotOwned`, `ErrInsufficientCredit`, `ErrInvalidRequest`, `ErrUnavailable`) or with
`errors.Is(err, &mutlucell.APIError{Code: "23"})`. Errors have `Permanent() bool`: true for codes that cannot succeed on
retry (authentication, foreign originator, no credit, malformed request) and for local validation errors, false for
codes 24 and 25 (retry shortly), unknown codes and transport failures. Laravel Go's queue stops retrying a queued
notification when it is true. See the core README for the full list.

## Testing

Tests run the real package against an `httptest` server through `laraveltest`:

```go
fake := httptest.NewServer(...) // answers "$1#1"
client := laraveltest.New(t,
	laravel.Options{Packages: []laravel.Package{mutlucell.New()}},
	laraveltest.Env(map[string]string{
		"MUTLUCELL_USERNAME": "u", "MUTLUCELL_PASSWORD": "p", "MUTLUCELL_API_URL": fake.URL,
	}),
)
notification.Send(client.Context(), OrderShipped{...}, &user)
```

To assert on notifications without any HTTP, install `notificationtest.New(client)`.

## License

MIT.
