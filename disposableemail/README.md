# disposableemail

Find email addresses that belong to disposable (throwaway) email services. Standard library only, no framework needed.
Part of OzSuite for Go.

Laravel Go counterpart of [propaganistas/laravel-disposable-email](https://github.com/Propaganistas/Laravel-Disposable-Email)
by Propaganistas. Credit goes to the original authors. The bundled list is a snapshot of
[disposable/disposable-email-domains](https://github.com/disposable/disposable-email-domains) (MIT).

For Laravel Go (validation rule, `disposable:update` command, scheduler, cache) use the adapter module
[laravelgo/disposableemail](../laravelgo/disposableemail).
A community package, not an official Laravel package.

**Laravel Go compatibility:** the adapter module [laravelgo/disposableemail](../laravelgo/disposableemail) requires Laravel Go v0.3.0
since v0.1.1.

## Install

```shell
go get github.com/ozkanozcan/ozsuite-go/disposableemail
```

Requires Go 1.24 or newer.

## Usage

```go
checker, err := disposableemail.NewDefault(
	disposableemail.WithWhitelist("example.org"),   // never reported
	disposableemail.WithBlacklist("spam.example"),  // reported in addition to the list
	disposableemail.WithIncludeSubdomains(true),    // temp.abc.com when abc.com is listed
)
if err != nil {
	return err
}

checker.IsDisposable("someone@yopmail.com") // true
checker.IsIndisposable("me@gmail.com")      // true

// MX inspection: a rotated front domain whose mail servers belong to a listed
// service is caught too. This does a live DNS lookup (memoized).
checker.Check(ctx, "user@front-domain.example", true)
```

The check looks only at the text after the first `@`, lower-cased. A value without a domain is not disposable, so combine it
with an email validation.

### Keeping the list fresh

```go
domains, err := disposableemail.FetchAll(ctx, nil, []string{disposableemail.DefaultSource}) // merged, sorted
err = disposableemail.SaveFile("storage/framework/disposable_domains.json", domains)       // atomic

list, err := disposableemail.Load("storage/framework/disposable_domains.json") // stored list, else the bundled one
checker := disposableemail.New(list)
```

`HTTPFetcher` accepts http and https URLs only, limits the response size (32 MiB by default), requires a non-empty JSON array
of strings and never puts a URL query or user info into an error. Implement `Fetcher` (or use `FetcherFunc`) to fetch through
a proxy. A failing source fails the whole fetch, and an empty list is never saved, so a bad update cannot wipe the stored list.

## Coverage of the PHP package

| PHP feature | Status |
| --- | --- |
| Bundled domain list | done (snapshot of the same public source) |
| `isDisposable`, `isNotDisposable`, `isIndisposable` | done |
| Whitelist | done (also overrides a listed parent domain) |
| `include_subdomains` | done (label boundary match) |
| MX inspection and custom MX resolver | done |
| Multiple sources, custom fetcher | done (`Fetcher` interface instead of a class name) |
| Storage file, then bundled list | done |
| Cache, validation rule, command, scheduler | see the adapter |
| Blacklist | extra, not in the PHP package |
| Legacy `source` setting, legacy cache bugfix | not applicable |

Core estimate: 100% of the framework-independent behavior. See the adapter for the overall figure.

## Support and custom work

This package is built and maintained by [Özkan Özcan](https://ozkanozcan.com). See it running in the
[live demo](https://godemo.ozkanozcan.com).

Need a fix sooner, a custom feature, a port of another Laravel package, or a project moved to Laravel Go?
[Hire me](https://ozkanozcan.com/laravel-rust/?utm_source=github&utm_medium=readme&utm_campaign=ozsuite-go-disposableemail): I reply within one working day.

## License

MIT. See [LICENSE](LICENSE) and [NOTICE](NOTICE).
