# redirects

Turn `404` responses into redirects with a rule table, and keep track of the URLs that are missing. Standard library
only, no framework needed. Part of OzSuite for Go. It is the Go counterpart of the PHP package
[`spatie/laravel-missing-page-redirector`](https://github.com/spatie/laravel-missing-page-redirector) and of the
`laravel-404to301` Rust crate.

For Laravel Go use the adapter module, see [laravelgo/redirects](../laravelgo/redirects).
This is a community package, not an official Laravel package.

**Laravel Go compatibility:** the adapter module [laravelgo/redirects](../laravelgo/redirects) requires Laravel Go v0.3.0
since v0.1.1.

## Install

```shell
go get github.com/ozkanozcan/ozsuite-go/redirects
```

Requires Go 1.24 or newer.

## Usage

```go
src, err := redirects.NewMemorySource(
	redirects.Rule{From: "/old-about-us", To: "/about"},                          // 301 by default
	redirects.Rule{From: "/promo", To: "https://shop.example.com/", Code: 302},  // external target
	redirects.Rule{From: "/retired", Code: redirects.CodeGone},                   // 410, no target
)
if err != nil {
	return err // wraps redirects.ErrInvalidSource, ErrUnsafeTarget, ...
}

r, err := redirects.New(redirects.Config{LogMissing: true}, src,
	redirects.WithRecorder(redirects.NewMemoryRecorder(10000)))
if err != nil {
	return err // wraps redirects.ErrInvalidConfig
}

http.ListenAndServe(":8080", r.Middleware(mux))
```

`Middleware` calls the next handler. When it answers `404` to a `GET` or `HEAD` request and an active rule matches the
path, the response becomes the rule's redirect and the handler's body is dropped. Otherwise the miss is recorded and/or
logged and the original `404` goes out. The decision is taken when the handler writes its status, so nothing is
buffered. Without `net/http`, call `r.Resolve(ctx, redirects.Miss{...})` yourself.

### Rules

| Field | Meaning |
| --- | --- |
| `From` | Request path to match: starts with `/`, no query string or fragment. Matching is exact and case sensitive unless it uses the pattern syntax below; several leading slashes in the request collapse to one. |
| `To` | A path or an `http`/`https` URL (up to 255 characters), with optional `{name}` placeholders. `javascript:`, `data:` and every other scheme, control characters and surrounding whitespace are refused. A path without `/` is rooted. The query string of the request is not carried over. |
| `Code` | `301` (default), `302`, `303`, `307`, `308` or `410`. `410` answers "Gone" and needs no `To`. |
| `Disabled`, `Note` | Switch a rule off; free text. |

### Parameters and wildcards

```go
redirects.Rule{From: "/old-blog/{url}", To: "/new-blog/{url}"},          // one segment
redirects.Rule{From: "/old/{id?}", To: "/new/{id}", Code: 302},          // optional last segment
redirects.Rule{From: "/{y}/{m}/{slug}", To: "https://example.com/{slug}"}, // several parameters
redirects.Rule{From: "/docs/{path*}", To: "/handbook/{path}"},           // named catch-all
redirects.Rule{From: "/files/*", To: "/downloads"},                      // glob
```

| Syntax | Matches |
| --- | --- |
| `{name}` | Exactly one non-empty path segment (a whole segment, `/a-{x}` is invalid). |
| `{name?}` | Optional, last segment only: `/old/{id?}` matches `/old`, `/old/` and `/old/5`. An absent value is empty in the target. |
| `{name*}` | Named catch-all, last segment only: the rest of the path, one or more characters, `/` included. |
| `*` | Any run of characters, `/` included, like `glob_match` of the Rust crate (at most 3 per rule). Unlike ignore patterns, rule matching is case sensitive. |

Order: an exact rule always wins; then patterns by most literal segments, fewer `*`, a named catch-all after the
others, required before optional, then alphabetical. The order does not depend on insertion order.

Substitution: `{name}` in `To` is replaced with the captured value, URL-escaped (path escaping, query escaping after
`?`). A catch-all value keeps its `/` separators with empty, `.` and `..` segments refused, so a request can never
inject a host, a scheme or `//`: a placeholder may not sit where it decides the scheme or host (`{h}/x`,
`https://{h}.example.com/`, `//{h}/`; the rule is rejected with `ErrUnsafeTarget`), and a request whose value cannot be
escaped safely is not redirected. `ExpandTarget`, `ParsePattern` (`Match`, `Params`) and `IsPattern` are exported for
custom sources. A custom `Source.Find` returns the matching rule; the `Redirector` captures the parameters again from
that rule's `From`.

Validation at construction (`ValidateRule`, `Rule.Validate`, `NewMemorySource`, `MemorySource.Set`):
`ErrInvalidPattern` (malformed braces, bad name, `{x?}`/`{x*}` not last, more than 3 `*`), `ErrDuplicateParam` and
`ErrUnknownParam` (a `To` placeholder that `From` does not define).

A rule that points at its own path (`/a` to `/a?x=1`) is `ErrCircular`. `FindLoop(ctx, src, from, to)` follows the
active rules of a source and reports chains that loop back or run longer than ten hops (`*LoopError`, matches `ErrLoop`).
External targets are allowed on purpose: moving a page to another domain is a normal redirect.

### Config

| Field | Default | Meaning |
| --- | --- | --- |
| `Disabled` | `false` | Pass every request through. |
| `IgnorePatterns` | `DefaultIgnorePatterns()` | `fnmatch` globs (`*`, `?`, `[a-z]`, `[!a-z]`, `\`), case insensitive. Static assets, `/favicon*`, `/robots.txt`, `/sitemap*`, `/.well-known/*`. A non-nil empty slice ignores nothing. |
| `DefaultCode` | `301` | Status of rules whose `Code` is zero. |
| `RedirectStatusCodes` | `[404]` | Response statuses that trigger a rule lookup (each 400 to 599), like `redirect_status_codes` of the PHP package. |
| `RedirectAllErrors` | `false` | Trigger the lookup for every status of 400 and above. `Redirector.ShouldRedirect(status)` answers the question. |
| `LogMissing`, `LogChannel` | `false`, empty | Log every unhandled `404` as an `slog` warning with the `channel` attribute. |

Options: `WithRecorder(Recorder)`, `WithLogger(*slog.Logger)`.

### Sources and recorders

`Source` is one method, `Find(ctx, path) (Rule, bool, error)`; implement it on top of a database or file. A source that
also implements `HitCounter` is told about every redirect. `MemorySource` (rules, hit counts, `Set`, `Delete`, `Rules`,
`Hits`) and `MemoryRecorder` (`List`, `Prune`; at its limit new paths are dropped and known paths still count, paths over
255 characters are not stored) are the built-in ones. A failing source or recorder is logged and never changes the
response.

## Coverage of the PHP and Rust packages

Of [`spatie/laravel-missing-page-redirector`](https://github.com/spatie/laravel-missing-page-redirector):

| Feature | Status |
| --- | --- |
| Redirect map in configuration (old path to new path) | Supported: `Rule` values in a `Source` |
| Route-style parameters, several segments (`/old-blog/{url}` to `/new-blog/{url}`) | Supported |
| Optional parameters (`/old/{id?}`) | Supported (last segment) |
| Matched values substituted into the target | Supported, URL-escaped, open-redirect safe |
| Per-redirect status code (`['/new', 302]`), default 301 | Supported: `Rule.Code`, `Config.DefaultCode` |
| Redirect only on configured statuses (default 404, a list, all 400 and above) | Supported: `RedirectStatusCodes`, `RedirectAllErrors` |
| Custom redirector / finder classes | Replaced by the `Source` interface |
| Regex-style constraints on parameters (`where`) | Not supported |

Of the `laravel-404to301` Rust crate: exact rules, `glob_match`-style `*` wildcards in rules and ignore patterns,
status `410`, `Disabled`, `Note`, loop and unsafe-target validation, missing URL recording (in memory). Not covered: the
database-backed rules and missing-URL tables and models, migrations, the console commands (`redirect:missing`,
`redirect:prune-missing`, `redirect:sync`), CSV/JSON import, the lookup cache and `max_missing_urls` as an environment
variable. A database `Source` should do its own caching.

Added here: status `410`, `Disabled`, `HitCounter`, and a `Resolve` method that works without `net/http`.

## Errors

`ErrInvalidConfig`, `ErrMissingField`, `ErrInvalidSource`, `ErrUnsafeTarget`, `ErrTooLong`, `ErrInvalidCode`,
`ErrCircular`, `ErrLoop`, `ErrInvalidPattern`, `ErrDuplicateParam` and `ErrUnknownParam` work with `errors.Is`. Rule errors name the offending value.

## Testing

```shell
go test -race ./...
```

The tests use `httptest` only; nothing touches the network.

## Support and custom work

This package is built and maintained by [Özkan Özcan](https://ozkanozcan.com). See it running in the
[live demo](https://godemo.ozkanozcan.com).

Need a fix sooner, a custom feature, a port of another Laravel package, or a project moved to Laravel Go?
[Hire me](https://ozkanozcan.com/laravel-rust/?utm_source=github&utm_medium=readme&utm_campaign=ozsuite-go-redirects): I reply within one working day.

## License

MIT. See [LICENSE](LICENSE).
