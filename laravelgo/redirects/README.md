# laravelgo/redirects

Redirect `404` responses with rules, for [Laravel Go](https://laravel.com/go). A thin adapter over the
framework-independent [redirects](../../redirects) core module. Part of OzSuite for Go. It is the Go counterpart of the
PHP package [`spatie/laravel-missing-page-redirector`](https://github.com/spatie/laravel-missing-page-redirector) and of
the `laravel-404to301` Rust crate.

This is a community package, not an official Laravel package. Laravel Go is pre-1.0, so its API may change; all
framework code lives in this module, the core does not depend on it.

## Install

```shell
go get github.com/ozkanozcan/ozsuite-go/laravelgo/redirects
```

Requires Go 1.27 and Laravel Go v0.1.0 or newer; tested with v0.3.0. List the package in `bootstrap/app.go` and give it the rules:

```go
import (
	laravel "go.laravel.com"

	"github.com/ozkanozcan/ozsuite-go/laravelgo/redirects"
)

func Options() laravel.Options {
	return laravel.Options{
		Packages: []laravel.Package{
			redirects.New(func(cfg *redirects.Config) {
				cfg.Rules = append(cfg.Rules,
					redirects.Rule{From: "/old-about-us", To: "/about"},
					redirects.Rule{From: "/promo", To: "https://shop.example.com/", Code: 302},
					redirects.Rule{From: "/retired", Code: redirects.CodeGone},
					redirects.Rule{From: "/old-blog/{url}", To: "/new-blog/{url}"},
					redirects.Rule{From: "/old/{id?}", To: "/new/{id}", Code: 302},
				)
			}),
		},
	}
}
```

`Register` returns an error, so the application refuses to start, when a rule or a setting is invalid. It adds a
global middleware: it runs the request first, and when the response is a `404` to a `GET` or `HEAD` request (an unmatched
route or a handler that aborts with 404) and a rule matches, it answers with the rule's redirect instead. The query
string is not carried over. See the [core README](../../redirects/README.md) for the rule format.

Rules may use `{name}` segment parameters, optional `{name?}`, a named catch-all `{name*}` and `*` wildcards, and
substitute the captured values into the target (URL-escaped, never able to change the target host). Exact rules win,
then the most specific pattern. See "Parameters and wildcards" in the core README for the exact rules; `Register`
fails with `ErrInvalidPattern`, `ErrDuplicateParam` or `ErrUnknownParam` for a malformed rule.

Rules come from configure functions. For rules in a database, set `cfg.Source` to your own `redirects.Source`
(`Find(ctx, path)`, optionally with `Hit(ctx, rule)`); do not combine it with `cfg.Rules`. `cfg.Recorder` receives the
missing URLs (for example `redirects.NewMemoryRecorder(10000)`), `cfg.Logger` the warnings.

Reach the `Redirector` from any context with `redirects.From(ctx)`. Remove the middleware in `bootstrap/app.go` with
`m.Remove(redirects.Middleware{})` to place it on your own routes.

## Configuration

Put the settings in `.env` (see [.env.example](.env.example)). The names are those of the Rust crate and the PHP
package's `config/redirect404.php`.

| Variable | Default | Meaning |
| --- | --- | --- |
| `REDIRECT_404_ENABLED` | `true` | Install the middleware. |
| `REDIRECT_404_LOG_MISSING` | `true` | Log every unhandled 404 as an `slog` warning. |
| `REDIRECT_404_LOG_CHANNEL` | `daily` | Value of the `channel` log attribute. |
| `REDIRECT_404_DEFAULT_CODE` | `301` | Status of rules that name none. Checked at boot. |
| `REDIRECT_404_STATUS_CODES` | `404` | Comma-separated response statuses (400 to 599) that trigger a rule lookup, like `redirect_status_codes` of the PHP package. |
| `REDIRECT_404_ALL_ERRORS` | `false` | Trigger the lookup for every status of 400 and above; overrides the list. |
| `REDIRECT_404_IGNORE_PATTERNS` | static assets, `/favicon*`, `/robots.txt`, `/sitemap*`, `/.well-known/*` | Comma-separated `fnmatch` globs. |

Not read, because there is no database or cache in this adapter: `REDIRECT_404_DB_LOG`, `REDIRECT_404_CACHE_TTL`,
`REDIRECT_404_CACHE_PREFIX`, `REDIRECT_404_MAX_MISSING_URLS`.

## Coverage

Of [`spatie/laravel-missing-page-redirector`](https://github.com/spatie/laravel-missing-page-redirector):

| Feature | Status |
| --- | --- |
| Redirect map in configuration | Supported: `Config.Rules`, or a `Source` of your own |
| Route-style parameters, several segments (`/old-blog/{url}`) | Supported |
| Optional parameters (`/old/{id?}`) | Supported (last segment) |
| Matched values substituted into the target | Supported, URL-escaped, open-redirect safe |
| Per-redirect status code, default 301 | Supported: `Rule.Code`, `REDIRECT_404_DEFAULT_CODE` |
| Redirect only on configured statuses (default 404) | Supported: `REDIRECT_404_STATUS_CODES`, `REDIRECT_404_ALL_ERRORS` |
| Regex-style parameter constraints | Not supported |

Of the `laravel-404to301` Rust crate: rules with `*` wildcards, status `410`, ignore patterns, loop validation, missing
URL recording (in memory). Not covered: database-backed rules and missing-URL models, migrations, console commands
(`redirect:missing`, `redirect:prune-missing`, `redirect:sync`), CSV/JSON import and the lookup cache.

## Errors

`errors.Is` works with the core sentinels re-exported here: `ErrInvalidConfig`, `ErrMissingField`, `ErrInvalidSource`,
`ErrUnsafeTarget`, `ErrTooLong`, `ErrInvalidCode`, `ErrCircular`, `ErrLoop`, `ErrInvalidPattern`, `ErrDuplicateParam`, `ErrUnknownParam`. `redirects.FindLoop` and
`redirects.ValidateRule` check a rule before you store it.

## Testing

Tests use `laraveltest.New` with the package listed in `Packages` and `client.WithoutRedirects()` to assert the
redirect itself:

```go
c := laraveltest.New(t, laravel.Options{Packages: []laravel.Package{redirects.New(withRules)}}).WithoutRedirects()
c.Get("/old").AssertStatus(301).AssertHeader("Location", "/new")
```

## License

MIT. See [LICENSE](LICENSE).
