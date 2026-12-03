# OzSuite for Go

Turkey-specific integrations for Go: SMS providers, messaging channels and
location data. Every package has two modules:

- a **core module** that uses only the Go standard library and works in any Go
  program (net/http, Gin, Echo, Fiber, CLI tools, workers), and
- a thin **Laravel Go adapter** under `laravelgo/` that registers the core as a
  [Laravel Go](https://laravel.com/go) package (service, notification channel,
  validation rules). Only the adapter depends on `go.laravel.com`.

These are community packages, not official Laravel packages.

| Package | Core module | Laravel Go adapter | PHP counterpart |
|---|---|---|---|
| NetGSM SMS | [`netgsm`](netgsm) | [`laravelgo/netgsm`](laravelgo/netgsm) | - |
| İleti Merkezi SMS | [`iletimerkezi`](iletimerkezi) | [`laravelgo/iletimerkezi`](laravelgo/iletimerkezi) | - |
| Mutlucell SMS | [`mutlucell`](mutlucell) | [`laravelgo/mutlucell`](laravelgo/mutlucell) | - |
| Telegram Bot API (notifications, webhooks) | [`telegram`](telegram) | [`laravelgo/telegram`](laravelgo/telegram) | `laravel-notification-channels/telegram` |
| WhatsApp Business Cloud API (notifications, webhooks) | [`whatsapp`](whatsapp) | [`laravelgo/whatsapp`](laravelgo/whatsapp) | - |
| Twilio SMS, MMS, calls | [`twilio`](twilio) | [`laravelgo/twilio`](laravelgo/twilio) | `laravel-notification-channels/twilio` |
| SendGrid mailer | [`sendgrid`](sendgrid) | [`laravelgo/sendgrid`](laravelgo/sendgrid) | `s-ichikawa/laravel-sendgrid-driver` |
| Turkey provinces, districts, regions, postal codes | [`turkiye`](turkiye) | [`laravelgo/turkiye`](laravelgo/turkiye) | - |
| Slugs for models | [`slug`](slug) | [`laravelgo/slug`](laravelgo/slug) | `spatie/laravel-sluggable`, `cviebrock/eloquent-sluggable` |
| Breadcrumbs | [`breadcrumbs`](breadcrumbs) | [`laravelgo/breadcrumbs`](laravelgo/breadcrumbs) | `diglactic/laravel-breadcrumbs` |
| Hashids | [`hashids`](hashids) | [`laravelgo/hashids`](laravelgo/hashids) | `vinkla/hashids` |
| reCAPTCHA, hCaptcha, Turnstile | [`captcha`](captcha) | [`laravelgo/captcha`](laravelgo/captcha) | `anhskohbo/no-captcha` |
| Redirects for missing pages | [`redirects`](redirects) | [`laravelgo/redirects`](laravelgo/redirects) | `spatie/laravel-missing-page-redirector` |
| QR codes | [`qrcode`](qrcode) | [`laravelgo/qrcode`](laravelgo/qrcode) | `simplesoftwareio/simple-qrcode` |
| HTML purifier | [`purifier`](purifier) | [`laravelgo/purifier`](laravelgo/purifier) | `mews/purifier`, `stevebauman/purify` |
| Barcodes, 1D and 2D (all milon types) | [`barcode`](barcode) | [`laravelgo/barcode`](laravelgo/barcode) | `milon/barcode` |
| GeoIP | [`geoip`](geoip) | [`laravelgo/geoip`](laravelgo/geoip) | `torann/geoip`, `stevebauman/location` |
| Public holidays | [`holidays`](holidays) | [`laravelgo/holidays`](laravelgo/holidays) | `spatie/holidays` |
| PayPal REST API | [`paypal`](paypal) | [`laravelgo/paypal`](laravelgo/paypal) | `srmklive/paypal` |
| Trends per period for charts | [`trend`](trend) | [`laravelgo/trend`](laravelgo/trend) | `flowframe/laravel-trend` |
| Seeders from existing rows | [`seedgen`](seedgen) | [`laravelgo/seedgen`](laravelgo/seedgen) | `orangehill/iseed` |
| Migrations from an existing database | [`migrationgen`](migrationgen) | [`laravelgo/migrationgen`](laravelgo/migrationgen) | `kitloong/laravel-migrations-generator` |

Most core modules use only the standard library. `qrcode`, `purifier`, `barcode` and `geoip` build on one mature
library each (named in their READMEs).

## Install

Install only what you use. Each module is versioned on its own:

```shell
go get github.com/ozkanozcan/ozsuite-go/netgsm            # any Go program
go get github.com/ozkanozcan/ozsuite-go/laravelgo/netgsm  # Laravel Go application
```

Core modules need Go 1.24 or newer. Adapters need Go 1.27 or newer, as Laravel
Go does.

## Laravel Go in one look

```go
// bootstrap/app.go
Packages: []laravel.Package{
	netgsm.New(),   // github.com/ozkanozcan/ozsuite-go/laravelgo/netgsm
	turkiye.New(),  // github.com/ozkanozcan/ozsuite-go/laravelgo/turkiye
},
```

Each module's README covers its settings, notification channel and errors.

## Related

- Rust crates for Laravel Rust: search crates.io for the `ozsuite` keyword.
- PHP packages for classic Laravel: `laravel-turkiye`, `laravel-turkiye-kargo`
  on Packagist.

## Development

The repository is a Go workspace (`go.work`). Run checks per module:

```shell
cd netgsm && go vet ./... && go test ./...
```

Releases use directory-prefixed tags, for example `netgsm/v0.1.0` and
`laravelgo/netgsm/v0.1.0`.

## License

MIT
