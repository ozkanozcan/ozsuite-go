# laravelgo/sendgrid

SendGrid mail transport for [Laravel Go](https://laravel.com/go). A thin adapter over the framework-independent
[sendgrid](../../sendgrid) core module. Part of OzSuite for Go.

It is the Go counterpart of the PHP package [`s-ichikawa/laravel-sendgrid-driver`](https://github.com/s-ichikawa/laravel-sendgrid-driver)
and of the `laravel-sendgrid` Rust crate. This is a community package, not an official Laravel package. Laravel Go is
pre-1.0, so its API may change; all framework code lives in this module, the core does not depend on it.

## Install

```shell
go get github.com/ozkanozcan/ozsuite-go/laravelgo/sendgrid
```

Requires Go 1.27 and Laravel Go v0.1.0 or newer; tested with v0.3.0. List the package in `bootstrap/app.go`:

```go
import (
	laravel "go.laravel.com"

	"github.com/ozkanozcan/ozsuite-go/laravelgo/sendgrid"
)

func Options() laravel.Options {
	return laravel.Options{
		Packages: []laravel.Package{sendgrid.New()},
	}
}
```

The package adds a mailer named `sendgrid` (`app.Mailer("sendgrid", transport)`). Set `MAIL_MAILER=sendgrid` to send
everything through SendGrid, or pick it per email: `mail.Use("sendgrid").To(user).Send(ctx, mails.Welcome{})`.

`sendgrid.New` accepts functions that change the settings after they are read from the environment:

```go
sendgrid.New(func(cfg *sendgrid.Config) { cfg.BaseURL = sendgrid.EUBaseURL })
```

## Configuration

Put the settings in `.env` (see [.env.example](.env.example)).

| Variable | Default | Meaning |
| --- | --- | --- |
| `SENDGRID_API_KEY` | none | API key with the "Mail Send" permission |
| `SENDGRID_ENDPOINT` | `https://api.sendgrid.com` | Base URL. Use `https://api.eu.sendgrid.com` for EU data residency |
| `SENDGRID_TIMEOUT` | `30` | Request timeout in seconds |

A missing key is a startup error (`Register` returns it) when `MAIL_MAILER` is `sendgrid`. Otherwise the mailer is
still registered and each send through it fails with `sendgrid.ErrMissingAPIKey`, so applications that install the
package but use another mailer in some environments still start. An invalid endpoint or timeout always stops startup.

## Sending

```go
err := mail.To(user).Send(ctx, mails.Welcome{})
```

Recipients, cc, bcc, reply-to, subject, text and HTML bodies, custom headers, attachments and inline images
(`Message.Inline`, sent with `disposition: inline` and a `content_id`) are converted to the SendGrid payload.
`Message.Tags` are sent as `custom_args`. Duplicate addresses across to/cc/bcc are removed. A message with a template
needs no body.

### SendGrid-specific options

`sendgrid.Options` is a transport option (`mail.TransportOption`) read only by this transport and kept when the email is
queued:

```go
func (m Welcome) Build() mail.Message {
	return mail.Message{
		Subject: "Welcome",
		Options: []mail.TransportOption{sendgrid.Options{
			TemplateID:          "d-123",
			DynamicTemplateData: map[string]any{"first_name": "Taylor"},
			Categories:          []string{"welcome"},
			CustomArgs:          map[string]string{"user_id": "7"},
			Sandbox:             true,
		}},
	}
}
```

Fields: `TemplateID`, `DynamicTemplateData`, `Categories`, `CustomArgs`, `SendAt`, `BatchID`, `ASM`, `IPPoolName`,
`MailSettings`, `TrackingSettings`, `Sandbox` and `Extra` (any other top-level field, which overrides built ones).

## Using the client directly

```go
client := sendgrid.From(ctx) // panics when the package is not installed; nil when no API key is configured
receipt, err := client.Send(ctx, sendgrid.Mail{...})
```

The adapter re-exports `Client`, `Mail`, `Address`, `Attachment`, `ASM`, `Receipt`, `APIError` and the error sentinels.
`sendgrid.NewTransport(client)` wraps any core client as a `mail.Transport`, for example to register a second mailer
for another account with `app.Mailer("marketing", sendgrid.NewTransport(client))`.

## Error handling

SendGrid refusals are returned as `*mail.RejectedError` (provider `SendGrid`, the HTTP status) wrapping a
`*sendgrid.APIError`, so both `errors.As` targets work, and `errors.Is(err, sendgrid.ErrAuth)` (also `ErrBadRequest`,
`ErrRateLimited`, `ErrServer`) sees through it. `Permanent()` is true for a 4xx other than 408, 409 and 429, so a queued
email fails without retries on those and retries otherwise. Emails SendGrid would refuse locally (no body and no
template, a nameless attachment) fail with the core sentinels, all permanent. API keys never appear in errors.

## Differences from the Rust crate and the Laravel Go resend transport

- The transport sends with the core module's own `net/http` client, not Laravel Go's `httpclient`, so
  `httpclienttest` fakes do not intercept it. Test with an `httptest` server and `SENDGRID_ENDPOINT`, as this module does.
- SendGrid has no idempotency key, so `email.ID` is not sent.
- `Options.CustomArgs` values are strings; the Rust crate accepted any JSON value.

## Testing

Tests run the real package against an `httptest` server through `laraveltest`:

```go
fake := httptest.NewServer(...) // answers 202
client := laraveltest.New(t,
	laravel.Options{Packages: []laravel.Package{sendgrid.New()}},
	laraveltest.Env(map[string]string{
		"MAIL_MAILER": "sendgrid", "SENDGRID_API_KEY": "SG.test", "SENDGRID_ENDPOINT": fake.URL,
	}),
)
err := mail.To(mail.Address{Email: "taylor@example.com"}).Send(client.Context(), mail.Message{Subject: "Hi", Text: "Hello"})
```

To assert on mail without any HTTP, install `mailtest.New(client)`.

## License

MIT.
