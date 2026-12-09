# netgsm

[NetGSM](https://www.netgsm.com.tr) SMS REST v2 client for Go. Standard library only, no framework needed.
Part of OzSuite for Go. It is the Go counterpart of the `laravel-netgsm` Rust crate.

For Laravel Go notifications use the adapter module, see [laravelgo/netgsm](../laravelgo/netgsm).
This is a community package, not an official Laravel package.

**Laravel Go compatibility:** the adapter module [laravelgo/netgsm](../laravelgo/netgsm) requires Laravel Go v0.3.0
since v0.1.1.

## Install

```shell
go get github.com/ozkanozcan/ozsuite-go/netgsm
```

Requires Go 1.24 or newer.

## Usage

```go
client, err := netgsm.New(netgsm.Config{
	Usercode: os.Getenv("NETGSM_USERCODE"),
	Password: os.Getenv("NETGSM_PASSWORD"),
	Header:   "MYBRAND", // approved sender name (msgheader)
})
if err != nil {
	return err // wraps netgsm.ErrInvalidConfig
}

// One text, one number. Any Turkish format works: 0532..., +90532..., 532...
receipt, err := client.Send(ctx, netgsm.Message{To: "0532 123 45 67", Text: "Merhaba"})

// One text, many numbers (1:N), one request.
client.SendMany(ctx, []string{"05321234567", "+905441234567"}, netgsm.Message{Text: "Kampanya basladi"})

// A different text per number (N:N), one request.
client.SendBulk(ctx, []netgsm.Entry{
	{To: "5321234567", Text: "Ayse, 10 TL"},
	{To: "5441234567", Text: "Mehmet, 20 TL"},
}, netgsm.Options{})

// Scheduling, header and encoding per message.
client.Send(ctx, netgsm.Message{To: "5321234567", Text: "Hatirlatma", Options: netgsm.Options{
	Header:   "OTHERBRAND",
	Encoding: netgsm.EncodingDefault,
	StartAt:  time.Date(2026, 12, 24, 9, 30, 0, 0, istanbul), // converted to Turkey time (UTC+3)
}})

// OTP endpoint, cancel a scheduled job, balance.
client.SendOTP(ctx, "5321234567", "Kodunuz: 482913", netgsm.Options{})
client.Cancel(ctx, receipt.JobID)
balance, err := client.Balance(ctx) // balance.Total(), balance.Entries, balance.Raw
```

Endpoints (same request format as the Rust crate): `POST /sms/rest/v2/send`, `/sms/rest/v2/otp`,
`/sms/rest/v2/cancel` with HTTP Basic auth and a JSON body, and `POST /balance` with the credentials in the body.
Numbers are sent as `5XXXXXXXXX`; `ParsePhone` also gives the `905XXXXXXXXX` form through `PhoneNumber.International()`.

### Config and options

| Field | Meaning |
| --- | --- |
| `Usercode`, `Password` | Required. The password is redacted from `fmt` output and never logged. |
| `Header` | Default sender name. Required to send unless `Options.Header` is set. |
| `Encoding` | `EncodingTurkish` (default, sends `encoding: "TR"`) or `EncodingDefault` (GSM alphabet). |
| `AppName`, `IYSFilter`, `PartnerCode` | Optional `appname`, `iysfilter`, `partnercode` values. |
| `Timeout`, `ConnectTimeout`, `Proxy` | Settings of the default HTTP client (30s, 10s, none). |

`New(cfg, opts...)` options: `WithHTTPClient(*http.Client)`, `WithBaseURL(string)` for proxies and tests,
`WithLogger(*slog.Logger)` for one debug line per send (texts are never logged).

## Errors

Every method that talks to the network takes a `context.Context` first.

- NetGSM refusals are `*APIError` with `Endpoint`, `Code`, `Description`, `HTTPStatus`, plus
  `Message()` (English) and `MessageTR()` (Turkish) for every documented code. The same code can differ by
  endpoint (50 and 60), so the error remembers which endpoint answered.
- Match errors with `errors.Is`: a category sentinel (`ErrAuth`, `ErrInvalidHeader`, `ErrInvalidMessage`,
  `ErrInvalidNumber`, `ErrInvalidParameter`, `ErrRateLimited`, `ErrSystem`) or an exact code,
  `errors.Is(err, &netgsm.APIError{Code: netgsm.CodeAuth})`. The code constants are `Code*`.
- Local problems wrap exported sentinels: `ErrInvalidConfig`, `ErrMissingCredentials`, `ErrMissingHeader`,
  `ErrMissingRecipient`, `ErrEmptyMessage`, `ErrMessageTooLong`, `ErrNothingToSend`, `ErrInvalidPhone`,
  `ErrInvalidEncoding`. They are raised before any request is made.
- `Permanent() bool` is true for errors that retrying cannot fix: codes 20, 30, 40, 41, 50, 51, 52, 60, 70 and
  every local error. It is false for rate limits (80, 85), NetGSM system errors (100, 101, 5000), unknown codes
  and transport failures. Laravel Go's queue reads this method to stop retrying.

```go
_, err := client.Send(ctx, msg)
var apiErr *netgsm.APIError
switch {
case errors.Is(err, netgsm.ErrAuth):
	// wrong usercode or password
case errors.As(err, &apiErr):
	log.Printf("NetGSM %s: %s", apiErr.Code, apiErr.MessageTR())
}
```

## Testing

The test suite uses `httptest` fake servers only and never calls NetGSM. Use `WithBaseURL(server.URL)` to point your own
tests at a fake server.

## Not verified against live NetGSM

Taken from NetGSM's official REST v2 material, as in the Rust crate. Treat with care: the recipient format
(`5XXXXXXXXX` as in the official examples), the balance endpoint and its response shape (`Balance.Raw` keeps the full
answer), and the values of `iysfilter` (passed through unchanged). NetGSM also publishes a newer v3 API; this
module implements v2.

## Support and custom work

This package is built and maintained by [Özkan Özcan](https://ozkanozcan.com). See it running in the
[live demo](https://godemo.ozkanozcan.com).

Need a fix sooner, a custom feature, a port of another Laravel package, or a project moved to Laravel Go?
[Hire me](https://ozkanozcan.com/laravel-rust/?utm_source=github&utm_medium=readme&utm_campaign=ozsuite-go-netgsm): I reply within one working day.

## License

MIT.
