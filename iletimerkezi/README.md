# iletimerkezi

[İleti Merkezi](https://www.iletimerkezi.com) SMS JSON API client for Go. Standard library only, no framework needed.
Part of OzSuite for Go. It is the Go counterpart of the `laravel-iletimerkezi` Rust crate.

For Laravel Go notifications use the adapter module, see [laravelgo/iletimerkezi](../laravelgo/iletimerkezi).
This is a community package, not an official Laravel package.

**Laravel Go compatibility:** the adapter module [laravelgo/iletimerkezi](../laravelgo/iletimerkezi) requires Laravel Go v0.3.0
since v0.1.1.

## Install

```shell
go get github.com/ozkanozcan/ozsuite-go/iletimerkezi
```

Requires Go 1.24 or newer.

## Usage

```go
client, err := iletimerkezi.New(iletimerkezi.Config{
	Key:    os.Getenv("ILETIMERKEZI_KEY"),
	Hash:   os.Getenv("ILETIMERKEZI_HASH"),
	Sender: "MYBRAND", // approved sender, at most 11 characters, no Turkish characters
})
if err != nil {
	return err // wraps iletimerkezi.ErrInvalidConfig
}

// One text, one number. Any Turkish format works: 0532..., +90532..., 532...
receipt, err := client.Send(ctx, iletimerkezi.Message{To: "0532 123 45 67", Text: "Merhaba"})

// One text, many numbers (1:N), one order.
client.SendMany(ctx, []string{"05321234567", "+905441234567"}, iletimerkezi.Message{Text: "Kampanya basladi"})

// A different text per number (N:N), one order. Numbers with the same text share one message entry.
client.SendBulk(ctx, []iletimerkezi.Entry{
	{To: "5321234567", Text: "Ayse, 10 TL"},
	{To: "5441234567", Text: "Mehmet, 20 TL"},
}, iletimerkezi.Options{})

// Schedule, sender and IYS per message.
client.Send(ctx, iletimerkezi.Message{To: "5321234567", Text: "Kodunuz: 482913", Options: iletimerkezi.Options{
	Sender:  "OTHERBRAND",
	SendAt:  time.Date(2026, 12, 24, 9, 30, 0, 0, istanbul), // converted to Turkey time (UTC+3), to the minute
	IYS:     iletimerkezi.Bool(false),                       // one-time codes are not commercial
	IYSList: iletimerkezi.IYSTradesperson,
}})

// Cancel a scheduled order, balance, approved senders.
client.Cancel(ctx, receipt.OrderID)
balance, err := client.Balance(ctx) // balance.Amount (TL), balance.SMS
senders, err := client.Senders(ctx)
```

Endpoints (same request format as the Rust crate): `POST /v1/send-sms/json`, `/v1/cancel-order/json`,
`/v1/get-balance/json` and `/v1/get-sender/json`, each with a JSON body
`{"request": {"authentication": {"key", "hash"}, ...}}`. İleti Merkezi takes the credentials in the body, not in a
header. Numbers are sent as `905XXXXXXXXX` (`PhoneNumber.National()` gives `5XXXXXXXXX`).

### Config and options

| Field | Meaning |
| --- | --- |
| `Key`, `Hash` | Required. Redacted from `fmt` output and never logged. |
| `Sender` | Default sender. Required to send unless `Options.Sender` is set. |
| `DisableIYS` | Zero value checks every message against IYS, which the law requires for commercial messages. `Options.IYS` overrides it per message. |
| `IYSList` | Default IYS list, `IYSIndividual` (`BIREYSEL`, the default) or `IYSTradesperson` (`TACIR`). |
| `Timeout`, `ConnectTimeout`, `Proxy` | Settings of the default HTTP client (30s, 10s, none). |

`New(cfg, opts...)` options: `WithHTTPClient(*http.Client)`, `WithBaseURL(string)` for proxies and tests,
`WithLogger(*slog.Logger)` for one debug line per send (texts, numbers and credentials are never logged).

The IYS brand code is set in the İleti Merkezi panel, not in the request (code `470` reminds you).

## Errors

Every method that talks to the network takes a `context.Context` first.

- İleti Merkezi refusals are `*APIError` with `Code`, `Description`, `HTTPStatus`, plus `Message()` (English) and
  `MessageTR()` (İleti Merkezi's own Turkish wording) for every documented code, and `Describe(code)`. When the
  answer carries no status code, `Code` is the HTTP status (for example `503` from a gateway), or `0`.
- Match errors with `errors.Is`: a category sentinel (`ErrAuth` 401, `ErrInsufficientBalance` 402, `ErrInvalidSender`
  450/459/460, `ErrDuplicate` 451, `ErrInvalidRecipient` 452/466, `ErrIYS` 468-470, `ErrOrderNotFound` 455,
  `ErrInvalidRequest` 400/422, `ErrUnavailable` 503) or an exact code,
  `errors.Is(err, &iletimerkezi.APIError{Code: iletimerkezi.CodeAuth})`. The code constants are `Code*`.
- Local problems wrap exported sentinels: `ErrInvalidConfig`, `ErrMissingCredentials`, `ErrMissingSender`,
  `ErrMissingRecipient`, `ErrEmptyMessage`, `ErrNothingToSend`, `ErrInvalidPhone`, `ErrInvalidIYSList`. They are
  raised before any request is made.
- `Permanent() bool` is true for errors that retrying cannot fix: codes 400, 401, 403, 404, 422, 450-455, 457-460,
  466-470, 475 and every local error. It is false for insufficient balance or quota (402, 405: topping up fixes it),
  456 (send date not reached), 503, report statuses (110-115), unknown codes and transport failures. Laravel Go's
  queue reads this method to stop retrying.

```go
_, err := client.Send(ctx, msg)
var apiErr *iletimerkezi.APIError
switch {
case errors.Is(err, iletimerkezi.ErrDuplicate):
	// the same text already went to the same recipients within ten minutes
case errors.As(err, &apiErr):
	log.Printf("İleti Merkezi %s: %s", apiErr.Code, apiErr.MessageTR())
}
```

## Testing

The test suite uses `httptest` fake servers only and never calls İleti Merkezi. Use `WithBaseURL(server.URL)` to
point your own tests at a fake server.

## Not verified against a live account

Like the Rust crate, this module is written from the official API documentation
(<https://github.com/iletimerkezi/apidocs-website>, published at <https://www.toplusmsapi.com>) and has not been
checked against a live account. The JSON API has no field for an IYS brand code or a Turkish-character flag; text is
plain UTF-8.

## Support and custom work

This package is built and maintained by [Özkan Özcan](https://ozkanozcan.com). See it running in the
[live demo](https://godemo.ozkanozcan.com).

Need a fix sooner, a custom feature, a port of another Laravel package, or a project moved to Laravel Go?
[Hire me](https://ozkanozcan.com/laravel-rust/?utm_source=github&utm_medium=readme&utm_campaign=ozsuite-go-iletimerkezi): I reply within one working day.

## License

MIT.
