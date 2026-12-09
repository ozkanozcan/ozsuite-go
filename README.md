# OzSuite for Go

Open-source packages for Go and Laravel Go: ports of popular Laravel packages
(roles and permissions, GraphQL, slugs, QR codes, captcha and more) next to
Turkey-specific integrations such as SMS providers and location data. Every
package has two modules:

- a **core module** that uses only the Go standard library and works in any Go
  program (net/http, Gin, Echo, Fiber, CLI tools, workers), and
- a thin **Laravel Go adapter** under `laravelgo/` that registers the core as a
  [Laravel Go](https://laravel.com/go) package (service, notification channel,
  validation rules). Only the adapter depends on `go.laravel.com`.

These are community packages, not official Laravel packages.

To see every package working in one Laravel Go application, run the
[ozsuite-go-demo](https://github.com/ozkanozcan/ozsuite-go-demo).

| Package | Core module | Laravel Go adapter | PHP counterpart |
|---|---|---|---|
| NetGSM SMS | [`netgsm`](netgsm) | [`laravelgo/netgsm`](laravelgo/netgsm) | - |
| İleti Merkezi SMS | [`iletimerkezi`](iletimerkezi) | [`laravelgo/iletimerkezi`](laravelgo/iletimerkezi) | - |
| Mutlucell SMS | [`mutlucell`](mutlucell) | [`laravelgo/mutlucell`](laravelgo/mutlucell) | - |
| Telegram Bot API (notifications, webhooks) | [`telegram`](telegram) | [`laravelgo/telegram`](laravelgo/telegram) | `laravel-notification-channels/telegram` |
| WhatsApp Business Cloud API (notifications, webhooks) | [`whatsapp`](whatsapp) | [`laravelgo/whatsapp`](laravelgo/whatsapp) | - |
| Twilio SMS, MMS, calls | [`twilio`](twilio) | [`laravelgo/twilio`](laravelgo/twilio) | `laravel-notification-channels/twilio` |
| Firebase Cloud Messaging | [`fcm`](fcm) | [`laravelgo/fcm`](laravelgo/fcm) | `laravel-notification-channels/fcm` |
| Web Push (VAPID, browser notifications) | [`webpush`](webpush) | [`laravelgo/webpush`](laravelgo/webpush) | `laravel-notification-channels/webpush` |
| SendGrid mailer | [`sendgrid`](sendgrid) | [`laravelgo/sendgrid`](laravelgo/sendgrid) | `s-ichikawa/laravel-sendgrid-driver` |
| Turkey provinces, districts, regions, postal codes | [`turkiye`](turkiye) | [`laravelgo/turkiye`](laravelgo/turkiye) | - |
| Slugs for models | [`slug`](slug) | [`laravelgo/slug`](laravelgo/slug) | `spatie/laravel-sluggable`, `cviebrock/eloquent-sluggable` |
| Breadcrumbs | [`breadcrumbs`](breadcrumbs) | [`laravelgo/breadcrumbs`](laravelgo/breadcrumbs) | `diglactic/laravel-breadcrumbs` |
| Hashids | [`hashids`](hashids) | [`laravelgo/hashids`](laravelgo/hashids) | `vinkla/hashids` |
| UUIDs (versions 1 to 8) | [`uuid`](uuid) | [`laravelgo/uuid`](laravelgo/uuid) | `webpatser/laravel-uuid` |
| Flash notifications | [`flash`](flash) | [`laravelgo/flash`](laravelgo/flash) | `laracasts/flash` |
| Image captcha, reCAPTCHA, hCaptcha, Turnstile | [`captcha`](captcha) | [`laravelgo/captcha`](laravelgo/captcha) | `mews/captcha`, `anhskohbo/no-captcha` |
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
| User agent parsing | [`agent`](agent) | [`laravelgo/agent`](laravelgo/agent) | `jenssegers/agent` |
| Browser, platform and device detection | [`browserdetect`](browserdetect) | [`laravelgo/browserdetect`](laravelgo/browserdetect) | `hisorange/browser-detect` |
| Disposable email validation | [`disposableemail`](disposableemail) | [`laravelgo/disposableemail`](laravelgo/disposableemail) | `propaganistas/laravel-disposable-email` |
| Log viewer page | [`logviewer`](logviewer) | [`laravelgo/logviewer`](laravelgo/logviewer) | `rap2hpoutre/laravel-log-viewer` |
| Fake logger for tests | [`logfake`](logfake) | [`laravelgo/logfake`](laravelgo/logfake) | `timacdonald/log-fake` |
| Initials avatars | [`avatar`](avatar) | [`laravelgo/avatar`](laravelgo/avatar) | `laravolt/avatar` |
| Sortable columns | [`columnsortable`](columnsortable) | [`laravelgo/columnsortable`](laravelgo/columnsortable) | `kyslik/column-sortable` |
| Cloudflare trusted proxies | [`cloudflare`](cloudflare) | [`laravelgo/cloudflare`](laravelgo/cloudflare) | `monicahq/laravel-cloudflare` |
| XSS input protection | [`xssprotection`](xssprotection) | [`laravelgo/xssprotection`](laravelgo/xssprotection) | `protonemedia/laravel-xss-protection` |
| Excel and CSV import and export | [`fastexcel`](fastexcel) | [`laravelgo/fastexcel`](laravelgo/fastexcel) | `rap2hpoutre/fast-excel` |
| Revision history for models | [`revisionable`](revisionable) | [`laravelgo/revisionable`](laravelgo/revisionable) | `venturecraft/revisionable` |
| Model filters from request input | [`modelfilter`](modelfilter) | [`laravelgo/modelfilter`](laravelgo/modelfilter) | `tucker-eric/eloquentfilter` |
| Query result cache | [`querycache`](querycache) | [`laravelgo/querycache`](laravelgo/querycache) | `rennokki/laravel-eloquent-query-cache` |
| Mollie payments | [`mollie`](mollie) | [`laravelgo/mollie`](laravelgo/mollie) | `mollie/laravel-mollie` |
| Roles, permissions and teams | [`laratrust`](laratrust) | [`laravelgo/laratrust`](laravelgo/laratrust) | `santigarcor/laratrust` |
| Abilities and roles | [`bouncer`](bouncer) | [`laravelgo/bouncer`](laravelgo/bouncer) | `silber/bouncer` |
| Geocoding with chained providers | [`geocoder`](geocoder) | [`laravelgo/geocoder`](laravelgo/geocoder) | `toin0u/geocoder-laravel` |
| OpenAI API client | [`openai`](openai) | [`laravelgo/openai`](laravelgo/openai) | `openai-php/laravel` |
| Nested set trees | [`nestedset`](nestedset) | [`laravelgo/nestedset`](laravelgo/nestedset) | `kalnoy/nestedset` |
| Locale URL prefixes and localized routes | [`localization`](localization) | [`laravelgo/localization`](laravelgo/localization) | `mcamara/laravel-localization` |
| Search across models | [`crosssearch`](crosssearch) | [`laravelgo/crosssearch`](laravelgo/crosssearch) | `protonemedia/laravel-cross-eloquent-search` |
| SDL-first GraphQL server (87 of 97 directives) | [`lighthouse`](lighthouse) | [`laravelgo/lighthouse`](laravelgo/lighthouse) | `nuwave/lighthouse` |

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

Every adapter under `laravelgo/` requires Laravel Go v0.3.0 and is tested with it on each push:
[![Laravel Go compatibility](https://github.com/ozkanozcan/ozsuite-go/actions/workflows/laravel-go.yml/badge.svg)](https://github.com/ozkanozcan/ozsuite-go/actions/workflows/laravel-go.yml)
The [demo application](https://github.com/ozkanozcan/ozsuite-go-demo) runs 44 of them together on the same release.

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

## Support and custom work

This package is built and maintained by [Özkan Özcan](https://ozkanozcan.com). See it running in the
[live demo](https://godemo.ozkanozcan.com).

Need a fix sooner, a custom feature, a port of another Laravel package, or a project moved to Laravel Go?
[Hire me](https://ozkanozcan.com/laravel-rust/?utm_source=github&utm_medium=readme&utm_campaign=ozsuite-go): I reply within one working day.

## License

MIT
