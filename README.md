# OzSuite for Go

Turkey-specific integrations for Go: SMS providers, messaging channels and
location data. Every package has two modules:

- a **core module** that uses only the Go standard library and works in any Go
  program (net/http, Gin, Echo, Fiber, CLI tools, workers), and
- a thin **Laravel Go adapter** under `laravelgo/` that registers the core as a
  [Laravel Go](https://laravel.com/go) package (service, notification channel,
  validation rules). Only the adapter depends on `go.laravel.com`.

These are community packages, not official Laravel packages.

| Package | Core module | Laravel Go adapter |
|---|---|---|
| NetGSM SMS | [`netgsm`](netgsm) | [`laravelgo/netgsm`](laravelgo/netgsm) |
| İleti Merkezi SMS | [`iletimerkezi`](iletimerkezi) | [`laravelgo/iletimerkezi`](laravelgo/iletimerkezi) |
| Mutlucell SMS | [`mutlucell`](mutlucell) | [`laravelgo/mutlucell`](laravelgo/mutlucell) |
| Telegram Bot API | [`telegram`](telegram) | [`laravelgo/telegram`](laravelgo/telegram) |
| WhatsApp Business Cloud API | [`whatsapp`](whatsapp) | [`laravelgo/whatsapp`](laravelgo/whatsapp) |
| Turkey provinces, districts, regions, postal codes | [`turkiye`](turkiye) | [`laravelgo/turkiye`](laravelgo/turkiye) |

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
