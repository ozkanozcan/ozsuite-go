# laravelgo/disposableemail

Disposable email validation for [Laravel Go](https://laravel.com): an `Indisposable` validation rule, a disposable domain
list kept in storage and cache, the `disposable:update` command and a scheduler hook.

Laravel Go counterpart of [propaganistas/laravel-disposable-email](https://github.com/Propaganistas/Laravel-Disposable-Email)
by Propaganistas. Credit goes to the original authors. It is an adapter over the framework-free core module
[disposableemail](../../disposableemail).

A community package, not an official Laravel package.

## Install

```shell
go get github.com/ozkanozcan/ozsuite-go/laravelgo/disposableemail
```

Register it in `bootstrap/app.go`:

```go
Packages: []laravel.Package{disposableemail.New()},
```

## Usage

```go
rule.Field(&f.Email, rule.Required, rule.Email, disposableemail.Indisposable{})
rule.Field(&f.Email, rule.Required, disposableemail.Indisposable{MX: true}) // also inspect MX records

disposableemail.From(ctx).IsDisposable("someone@yopmail.com") // the configured Checker
```

`Indisposable` accepts an empty value (add `rule.Required` when the field is mandatory), fails a value that is not an email
with the standard email message, and fails a disposable address with "The :attribute must not be a disposable email
address.". `MX: true` does a live DNS lookup during validation, so leave it off where validation must stay offline.

The bundled list is used until `disposable:update` stores a fresher one:

```shell
go run . disposable:update
```

Schedule it with `DISPOSABLE_EMAIL_UPDATE_SCHEDULE=daily`, or choose the time yourself:

```go
app.Schedule(func(ctx context.Context, s *schedule.Schedule) {
	disposableemail.ScheduleUpdate(s, "30 3 * * *")
})
```

`Package.Update(ctx)` does the same from code (for example a job) and `Package.Flush(ctx)` goes back to the bundled list.
A running server notices a list updated by another process (the command) within `DISPOSABLE_EMAIL_REFRESH` seconds, through
a small version key in the cache, or the storage file's modification time when the cache is off. A failed update never
changes the stored list.

## Configuration

| Variable | Default | Meaning |
| --- | --- | --- |
| `DISPOSABLE_EMAIL_SOURCES` | jsDelivr copy of disposable/disposable-email-domains | Comma separated URLs returning JSON arrays of domains |
| `DISPOSABLE_EMAIL_STORAGE` | `storage/framework/disposable_domains.json` | File holding the updated list |
| `DISPOSABLE_EMAIL_WHITELIST` | empty | Comma separated domains to allow |
| `DISPOSABLE_EMAIL_BLACKLIST` | empty | Comma separated extra domains to reject |
| `DISPOSABLE_EMAIL_INCLUDE_SUBDOMAINS` | `false` | Also reject subdomains of listed domains |
| `DISPOSABLE_EMAIL_CACHE` | `true` | Share the list through the application cache |
| `DISPOSABLE_EMAIL_CACHE_STORE` | `default` | Cache store name, `default` for `CACHE_STORE` |
| `DISPOSABLE_EMAIL_CACHE_KEY` | `disposable_email:domains` | Cache key (the version is `<key>:version`) |
| `DISPOSABLE_EMAIL_CACHE_TTL` | `86400` | Seconds the cached list lives |
| `DISPOSABLE_EMAIL_REFRESH` | `300` | Seconds between looks for a list updated elsewhere |
| `DISPOSABLE_EMAIL_UPDATE_SCHEDULE` | empty | `hourly`, `daily`, `weekly`, `monthly` or a cron expression; empty means not scheduled |
| `DISPOSABLE_EMAIL_TIMEOUT` | `30` | HTTP timeout of one source, seconds |

`disposableemail.New(func(c *disposableemail.Config) { ... })` changes the settings after they are read, and also sets what
has no variable: `Fetcher` (for a proxy or another transport), `HTTPClient` and `MXResolver`.

## Differences from the PHP package

- Go has no config files or facades: settings are environment variables and `From(ctx)` replaces the facade.
- The whitelist and blacklist are applied when the checker is built, so changing them never needs a cache flush. The PHP
  README notes that its cached list keeps the old whitelist.
- A whitelisted domain is always allowed, also when a parent domain is listed and subdomains are included.
- The rule is a value (`Indisposable{MX: true}`) instead of the string `indisposable:mx`.
- Sources must be http(s) URLs; a local file source needs a custom `Fetcher`.
- The failure message is fixed English text; there is no translation key `validation.indisposable`.
- The cache holds the list for `DISPOSABLE_EMAIL_CACHE_TTL` (Laravel Go's cache has no "forever"); after it expires the list is
  reloaded from storage.

## Coverage of the PHP package

| PHP feature | Status |
| --- | --- |
| Bundled domain list, storage file, cache | done |
| `indisposable` rule and `Indisposable` rule object | done (`Indisposable{}`) |
| `mx` parameter / `inspectMxRecords()` and MX resolver | done (`MX: true`, `Config.MXResolver`) |
| `disposable:update` command, multiple sources | done |
| Custom fetcher | done (`Config.Fetcher`) |
| Whitelist, `include_subdomains`, cache store and key | done |
| Service container binding and facade | done (`From(ctx)`) |
| Scheduling advice in the README | done as a built-in option (`DISPOSABLE_EMAIL_UPDATE_SCHEDULE`) |
| Blacklist | extra, not in the PHP package |
| `vendor:publish` of `config/disposable-email.php` | not applicable (environment variables) |
| Translatable message `validation.indisposable` | not done |
| Legacy `source` setting and legacy cache bugfix | not applicable |

Estimated coverage: about 92% of the PHP package including its Laravel integration.

## Test

```shell
go test ./...
```

Tests use `httptest` servers and never touch the network.

## License

MIT. See [LICENSE](LICENSE) and [NOTICE](NOTICE).
