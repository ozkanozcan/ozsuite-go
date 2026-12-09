# sendgrid

Client for SendGrid's v3 Mail Send API for Go. Standard library only, no framework needed.
Part of OzSuite for Go. It is the Go counterpart of the `laravel-sendgrid` Rust crate and ports the core of the PHP
package [`s-ichikawa/laravel-sendgrid-driver`](https://github.com/s-ichikawa/laravel-sendgrid-driver).

For Laravel Go mail use the adapter module, see [laravelgo/sendgrid](../laravelgo/sendgrid).
This is a community package, not an official Laravel package.

**Laravel Go compatibility:** the adapter module [laravelgo/sendgrid](../laravelgo/sendgrid) requires Laravel Go v0.3.0
since v0.1.1.

## Install

```shell
go get github.com/ozkanozcan/ozsuite-go/sendgrid
```

Requires Go 1.24 or newer.

## Usage

```go
client, err := sendgrid.New(sendgrid.Config{APIKey: os.Getenv("SENDGRID_API_KEY")})
if err != nil {
	return err // wraps sendgrid.ErrInvalidConfig
}

receipt, err := client.Send(ctx, sendgrid.Mail{
	From:    sendgrid.Address{Email: "hello@example.com", Name: "Acme"},
	To:      []sendgrid.Address{{Email: "taylor@example.com", Name: "Taylor"}},
	Subject: "Hi",
	Text:    "Hello",
	HTML:    "<p>Hello</p>",
})
fmt.Println(receipt.MessageID) // the X-Message-Id response header
```

Dynamic templates, categories, custom args, scheduling and sandbox mode:

```go
mail.Options = sendgrid.Options{
	TemplateID:          "d-123",
	DynamicTemplateData: map[string]any{"first_name": "Taylor"},
	Categories:          []string{"welcome"},
	CustomArgs:          map[string]string{"user_id": "7"},
	SendAt:              time.Now().Add(time.Hour).Unix(),
	ASM:                 &sendgrid.ASM{GroupID: 1234},
	Sandbox:             true, // validated by SendGrid, nothing delivered
	Extra:               map[string]any{"ip_pool_name": "transactional"}, // any other top-level field
}
```

Mapping: `Tags` become `custom_args` (`Options.CustomArgs` wins on a clash); an attachment with a `ContentID` gets
`disposition: inline`; one reply-to uses `reply_to`, several use `reply_to_list`; recipients repeated across
to/cc/bcc are de-duplicated (case-insensitively) because SendGrid rejects duplicates; the plain-text part is sent
before the HTML part; a template needs no body. `mail.Payload()` returns the JSON body without sending it.

For EU data residency: `sendgrid.New(cfg, sendgrid.WithBaseURL(sendgrid.EUBaseURL))`. Other options:
`WithHTTPClient`. `Config` has `Timeout` (default 30s) and `ConnectTimeout` (default 10s) for the default HTTP client.
Redirects are never followed.

## Error handling

- SendGrid refusals are `*sendgrid.APIError` (HTTP status, the parsed `errors` array, the start of the raw body). Match
  a group with `errors.Is(err, sendgrid.ErrAuth)` (401, 403), `ErrBadRequest` (400, 413, 422), `ErrRateLimited` (429)
  or `ErrServer` (5xx).
- `Permanent() bool` is true for a 4xx other than 408, 409 and 429, and for every local validation error:
  `ErrMissingAPIKey`, `ErrMissingFrom`, `ErrMissingRecipient`, `ErrMissingContent`, `ErrInvalidAttachment`,
  `ErrInvalidConfig`. These are raised before any request is made.
- Transport failures (connection, timeout, context cancellation) are returned wrapped, so `errors.Is(err,
  context.Canceled)` works. The API key never appears in errors or `fmt` output of `Config`.

## What is covered

Covered: Mail Send with personalizations (single), from, reply-to, subject, text/HTML, attachments, inline images,
headers, categories, custom args, dynamic templates, send_at, batch id, ASM, IP pool, mail and tracking settings,
sandbox mode, EU endpoint. Not covered: multiple personalizations per request (per-recipient substitutions or
templates), the Web API v3 endpoints other than Mail Send (suppressions, stats, templates management), webhook
verification.

## Testing

Tests use `httptest` servers only; no real SendGrid account is touched. Point `WithBaseURL` at your own
`httptest.NewServer` to test your code.

## Support and custom work

This package is built and maintained by [Özkan Özcan](https://ozkanozcan.com). See it running in the
[live demo](https://godemo.ozkanozcan.com).

Need a fix sooner, a custom feature, a port of another Laravel package, or a project moved to Laravel Go?
[Hire me](https://ozkanozcan.com/laravel-rust/?utm_source=github&utm_medium=readme&utm_campaign=ozsuite-go-sendgrid): I reply within one working day.

## License

MIT.
