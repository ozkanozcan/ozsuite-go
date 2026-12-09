# mutlucell

[Mutlucell](https://www.mutlucell.com.tr) XML SMS gateway client for Go. Standard library only, no framework needed.
Part of OzSuite for Go. It is the Go counterpart of the `laravel-mutlucell` Rust crate. This is an independent
community package and is not affiliated with Mutlucell.

For Laravel Go notifications use the adapter module, see [laravelgo/mutlucell](../laravelgo/mutlucell).
This is a community package, not an official Laravel package.

**Laravel Go compatibility:** the adapter module [laravelgo/mutlucell](../laravelgo/mutlucell) requires Laravel Go v0.3.0
since v0.1.1.

## Install

```shell
go get github.com/ozkanozcan/ozsuite-go/mutlucell
```

Requires Go 1.24 or newer.

## Usage

```go
client, err := mutlucell.New(mutlucell.Config{
	Username:   os.Getenv("MUTLUCELL_USERNAME"),
	Password:   os.Getenv("MUTLUCELL_PASSWORD"),
	Originator: "MYBRAND", // default sender name (org), at most 11 ASCII characters
})
if err != nil {
	return err // wraps mutlucell.ErrInvalidConfig
}

// One text, one number. Any Turkish format works: 0532..., +90532..., 532...
receipt, err := client.Send(ctx, mutlucell.Message{To: "0532 123 45 67", Text: "Merhaba"})

// One text, many numbers (1:N), one mesaj element.
client.SendMany(ctx, []string{"05321234567", "+905441234567"}, mutlucell.Message{Text: "Kampanya basladi"})

// A different text per number (N:N), one package.
client.SendBulk(ctx, []mutlucell.Entry{
	{To: "5321234567", Text: "Ayse, 10 TL"},
	{To: "5441234567", Text: "Mehmet, 20 TL"},
}, mutlucell.Options{})

// Scheduling, originator and charset per message.
client.Send(ctx, mutlucell.Message{To: "5321234567", Text: "Hatirlatma", Options: mutlucell.Options{
	Originator: "OTHERBRAND",
	Charset:    mutlucell.CharsetDefault,
	StartAt:    time.Date(2026, 12, 24, 9, 30, 0, 0, istanbul), // converted to Turkey time (UTC+3), no seconds
}})

// Credit, originators, delivery report, cancelling a scheduled package.
balance, err := client.Balance(ctx)        // balance.Credits
originators, err := client.Originators(ctx)
report, err := client.Report(ctx, receipt.ID) // []DeliveryStatus, each with Code, Description(), IsDelivered()
refunded, err := client.Cancel(ctx, receipt.ID)

// Blacklist.
client.AddToBlacklist(ctx, []string{"05321234567"})
client.RemoveFromBlacklist(ctx, []string{"05321234567"})
client.ClearBlacklist(ctx)
numbers, err := client.Blacklist(ctx)
```

Endpoints (same request format as the Rust crate): every call is a `POST` with `Content-Type: text/xml; charset=UTF-8`
and the credentials as `ka` and `pwd` attributes of the root element, under `https://smsgw.mutlucell.com/smsgw-ws/`:
`sndblkex` (send), `cnclblkex` (cancel), `gtcrdtex` (credit), `gtorgex` (originators), `gtblkrprtex` (package report),
`addblklst`, `dltblklst` and `gtblklst` (blacklist). Numbers are sent as `905XXXXXXXXX`. Every text and attribute
value is XML-escaped and characters XML cannot represent are dropped, so message text cannot change the request.
A request larger than the documented 8 MB is refused locally.

Turkish characters: the client sends `charset="turkish"` by default, so the Turkish letters arrive intact (one SMS holds
150 characters instead of 155; the characters S with cedilla, G with breve, c with cedilla, dotless i and dotted I
count double). `CharsetDefault` sends no charset and Mutlucell converts them to English letters; `CharsetUnicode` is for
other scripts.

### Config and options

| Field | Meaning |
| --- | --- |
| `Username`, `Password` | Required. The password (or API key) is redacted from `fmt` output and never logged. |
| `Originator` | Default sender name. Optional; at most 11 ASCII characters, checked before a request is made. |
| `Charset` | `CharsetTurkish` (default), `CharsetDefault` or `CharsetUnicode`. |
| `AppendUnsubscribeLink` | Append Mutlucell's opt-out link (`addLinkToEnd`). `Options.AppendUnsubscribeLink` overrides it. |
| `BrandCode` | IYS brand code for commercial messages (`brandCode`). |
| `Timeout`, `ConnectTimeout`, `Proxy` | Settings of the default HTTP client (30s, 10s, none). |

`Options` (per message or per bulk request): `Originator`, `Charset`, `StartAt` (`tarih`), `StopAt` (`bitis`, when
undelivered messages stop being retried), `AppendUnsubscribeLink`, `BrandCode`.

`New(cfg, opts...)` options: `WithHTTPClient(*http.Client)`, `WithBaseURL(string)` for proxies and tests,
`WithLogger(*slog.Logger)` for one debug line per send (texts and the password are never logged).

## Errors

Every method that talks to the network takes a `context.Context` first.

- Mutlucell refusals are `*APIError` with `Endpoint`, `Code` and `HTTPStatus`, plus `Message()` (English) and
  `MessageTR()` (Turkish) for the documented codes 20, 21, 22, 23, 24, 25, 27, 30 and 34. Mutlucell answers errors as a
  bare number instead of the `$...` success form. Anything else that is not a success, such as an HTML page from a
  proxy, becomes an `*APIError` with code `http_<status>`.
- Match errors with `errors.Is`: a category sentinel (`ErrAuth` for 23, 30 and 34, `ErrOriginatorNotOwned` for 21,
  `ErrInsufficientCredit` for 22, `ErrInvalidRequest` for 20, `ErrUnavailable` for 24 and 25) or an exact code,
  `errors.Is(err, &mutlucell.APIError{Code: mutlucell.CodeAuth})`. The code constants are `Code*`.
- Local problems wrap exported sentinels: `ErrInvalidConfig`, `ErrMissingCredentials`, `ErrMissingRecipient`,
  `ErrEmptyMessage`, `ErrNothingToSend`, `ErrInvalidPhone`, `ErrInvalidCharset`, `ErrInvalidOriginator`,
  `ErrPayloadTooLarge`, and `ErrUnexpectedResponse` for a success answer the module cannot read.
- `Permanent() bool` is true for errors that retrying cannot fix: codes 20, 21, 22, 23, 27, 30, 34 and every local
  error. It is false for codes 24 and 25 (another operation is active, the SMSC is stopped: retry shortly), unknown
  codes, HTTP failures and transport failures. Laravel Go's queue reads this method to stop retrying.
  `ErrUnexpectedResponse` is permanent on purpose: the request was accepted, so a retry could send the message twice.
- Delivery report states have the same treatment: `DescribeStatus(code)`, `DeliveryStatus.Description()` and
  `DescriptionTR()`.

```go
_, err := client.Send(ctx, msg)
var apiErr *mutlucell.APIError
switch {
case errors.Is(err, mutlucell.ErrAuth):
	// wrong credentials, inactive account or no API access
case errors.Is(err, mutlucell.ErrInsufficientCredit):
	// top up the credit
case errors.As(err, &apiErr):
	log.Printf("Mutlucell %s: %s", apiErr.Code, apiErr.MessageTR())
}
```

## Testing

The test suite uses `httptest` fake servers that assert the exact XML and never calls Mutlucell. Use
`WithBaseURL(server.URL)` to point your own tests at a fake server.

## Not verified against live Mutlucell

Implemented from Mutlucell's public XML API documentation (<https://www.mutlucell.com.tr/api>), as in the Rust crate.
No test talks to Mutlucell. Treat with care:

- The time zone of `tarih` and `bitis` (assumed Turkey local time, so the client converts to UTC+3) and that seconds are
  ignored; the documentation shows `yyyy-MM-dd HH:mm` only.
- The success answers of the package report and of the originator and blacklist lists are plain text whose exact shape
  comes from the documentation's examples. A bare one- or two-digit answer is treated as an error code, anything else
  as data. Report lines that do not read `number state` are skipped.
- The official example for deleting the whole blacklist (`isAll`) is not well-formed XML; `ClearBlacklist` sends
  `<dltblacklist ...><isAll>true</isAll></dltblacklist>`, the evident intent.
- Numbers are sent in the international `905XXXXXXXXX` form (the documentation says any format is accepted).
- Not implemented, as in the Rust crate: the inbound SMS, delivery summary (`gtsummaryex`) and per-number report
  (`srchblkrprtapi`) endpoints.

## Support and custom work

This package is built and maintained by [Özkan Özcan](https://ozkanozcan.com). See it running in the
[live demo](https://godemo.ozkanozcan.com).

Need a fix sooner, a custom feature, a port of another Laravel package, or a project moved to Laravel Go?
[Hire me](https://ozkanozcan.com/laravel-rust/?utm_source=github&utm_medium=readme&utm_campaign=ozsuite-go-mutlucell): I reply within one working day.

## License

MIT.
