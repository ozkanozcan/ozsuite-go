# laravelgo/netgsm

NetGSM SMS notifications for [Laravel Go](https://laravel.com/go). A thin adapter over the framework-independent
[netgsm](../../netgsm) core module. Part of OzSuite for Go.

This is a community package, not an official Laravel package. Laravel Go is pre-1.0, so its API may change; all
framework code lives in this module, the core does not depend on it.

## Install

```shell
go get github.com/ozkanozcan/ozsuite-go/laravelgo/netgsm
```

Requires Go 1.27 and Laravel Go v0.1.0 or newer; tested with v0.3.0. List the package in `bootstrap/app.go`:

```go
import (
	laravel "go.laravel.com"

	"github.com/ozkanozcan/ozsuite-go/laravelgo/netgsm"
)

func Options() laravel.Options {
	return laravel.Options{
		Packages: []laravel.Package{netgsm.New()},
	}
}
```

`netgsm.New` accepts functions that change the settings after they are read from the environment:

```go
netgsm.New(func(cfg *netgsm.Config) { cfg.Header = "OTHERBRAND" })
```

## Configuration

Put the settings in `.env` (see [.env.example](.env.example)). `Register` returns an error, so the application
refuses to start, when `NETGSM_USERCODE` or `NETGSM_PASSWORD` is missing.

| Variable | Default | Meaning |
| --- | --- | --- |
| `NETGSM_USERCODE` | none | Subscriber number (API user). Required. |
| `NETGSM_PASSWORD` | none | API password. Required. Never logged. |
| `NETGSM_HEADER` | none | Approved sender name (`msgheader`). Required to send unless set per message. |
| `NETGSM_ENCODING` | `TR` | `TR` keeps Turkish characters, `DEFAULT` uses the GSM alphabet. |
| `NETGSM_APPNAME` | none | Optional `appname`. |
| `NETGSM_IYS_FILTER` | none | Raw `iysfilter` value. |
| `NETGSM_PARTNER_CODE` | none | Raw `partnercode` value. |
| `NETGSM_API_URL` | `https://api.netgsm.com.tr` | API base URL, for proxies and tests. Also `Config.BaseURL`. |
| `NETGSM_TIMEOUT` | `30` | Request timeout in seconds. |
| `NETGSM_CONNECT_TIMEOUT` | `10` | Connect timeout in seconds. |
| `NETGSM_PROXY` | none | Proxy URL. |
| `NETGSM_LOGGING` | `false` | One debug log line per send (texts are never logged). |

## Notifications

The notifiable implements `netgsm.Notifiable`, and a notification adds a `netgsm.Message` to its `Channels`:

```go
// models/user.go
func (u User) NetGSMNumber() string { return u.Phone } // 0532 123 45 67, +90 532..., 532... all work

// notifications/order_shipped.go
func (n OrderShipped) Messages(user *models.User) (notification.Messages, error) {
	return notification.Messages{
		Channels: []any{
			netgsm.Message{Text: n.Number + " numarali siparisiniz yola cikti."},
			// netgsm.Message{Text: "...", To: "05441234567", Options: netgsm.Options{Header: "OTHERBRAND"}},
		},
	}, nil
}

err := notification.Send(ctx, OrderShipped{Number: "A-1042"}, &user)
```

The channel is named `netgsm`. An empty `NetGSMNumber()` skips SMS for that user, and a message's own `To` wins
over the notifiable's number. `netgsm.Message` has `Validate()` (non-empty text, length ceiling, known encoding),
so a bad message fails where the notification is built, and it round-trips through JSON, so it can be queued.

## Using the client directly

```go
client := netgsm.From(ctx) // panics when the package is not installed, like laravel.ServicesOf

receipt, err := client.Send(ctx, netgsm.Message{To: "5321234567", Text: "Merhaba"})
client.SendMany(ctx, numbers, netgsm.Message{Text: "Kampanya"})
client.SendBulk(ctx, entries, netgsm.Options{})
client.SendOTP(ctx, "5321234567", "Kodunuz: 482913", netgsm.Options{})
client.Cancel(ctx, receipt.JobID)
balance, err := client.Balance(ctx)
```

The adapter re-exports `Client`, `Message`, `Options`, `Entry`, `Encoding`, `SendReceipt`, `Balance`, `APIError` and the
error sentinels. For the `Code*` response code constants import the core module.

## Error handling

NetGSM refusals are `*netgsm.APIError` values. Match them with `errors.Is(err, netgsm.ErrAuth)` (also
`ErrInvalidHeader`, `ErrInvalidMessage`, `ErrInvalidNumber`, `ErrInvalidParameter`, `ErrRateLimited`, `ErrSystem`) or with
`errors.Is(err, &netgsm.APIError{Code: "30"})`. Errors have `Permanent() bool`: true for codes that cannot succeed on
retry (authentication, invalid header, text, number or parameters) and for local validation errors, false for rate limits,
NetGSM system errors and transport failures. Laravel Go's queue stops retrying a queued notification when it is true.
See the core README for the full list.

## Testing

Tests run the real package against an `httptest` server through `laraveltest`:

```go
fake := httptest.NewServer(...) // answers {"code":"00"}
client := laraveltest.New(t,
	laravel.Options{Packages: []laravel.Package{netgsm.New()}},
	laraveltest.Env(map[string]string{
		"NETGSM_USERCODE": "u", "NETGSM_PASSWORD": "p", "NETGSM_HEADER": "H", "NETGSM_API_URL": fake.URL,
	}),
)
notification.Send(client.Context(), OrderShipped{...}, &user)
```

To assert on notifications without any HTTP, install `notificationtest.New(client)`.

## License

MIT.
