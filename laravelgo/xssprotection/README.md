# laravelgo/xssprotection

XSS protection middleware for [Laravel Go](https://laravel.com/go). A thin adapter over the framework-independent
[xssprotection](../../xssprotection) core module. It is the Laravel Go counterpart of the PHP package
[`protonemedia/laravel-xss-protection`](https://github.com/protonemedia/laravel-xss-protection) by Pascal Baljet
(Protone Media). Part of OzSuite for Go.

A community package, not an official Laravel package. Laravel Go is pre-1.0, so its API may change; all framework code
lives in this module, the core does not depend on it.

The middleware sanitizes request input (query, JSON and form bodies, at any depth) with the
[purifier](../../purifier) module, which wraps [`bluemonday`](https://github.com/microcosm-cc/bluemonday). A malicious
value becomes `nil`, or the request is terminated with 403, or an event is dispatched, as you choose.

## Install

```shell
go get github.com/ozkanozcan/ozsuite-go/laravelgo/xssprotection
```

Requires Go 1.27 and Laravel Go v0.1.0 or newer; tested with v0.3.0. List the package in `bootstrap/app.go`:

```go
import (
	laravel "go.laravel.com"

	"github.com/ozkanozcan/ozsuite-go/laravelgo/xssprotection"
)

func Options() laravel.Options {
	return laravel.Options{
		Packages: []laravel.Package{xssprotection.New()},
	}
}
```

## Middleware

Put `CleanInput` on the routes that handle form submissions:

```go
route.Post("/account", accounts.Store).Middleware(xssprotection.CleanInput{})
```

Or set `XSS_PROTECTION_GLOBAL=true` to add it to the web and API stacks. Use those, or route middleware, rather than
the global stack: with terminate or event on, the middleware parses the input itself, and the global stack runs before
the route's body limits apply.

The middleware registers a `Transform` on the request, so the body is not read early. Only when terminate or event is
on does it parse the input, because it needs the result before the handler runs.

`CleanInput{Except: []string{"allow", "rows.*.html"}}` leaves those keys (dot paths, `*` wildcards) alone on that route.

### Skip requests and keys

```go
xssprotection.New(func(cfg *xssprotection.Config) {
	// skipWhen of the PHP package
	cfg.SkipWhen(func(r *web.Request) bool { return r.Is("admin/*") })
	// skipKeyWhen: sees the dot-path key, the value and the request
	cfg.SkipKeyWhen(func(key string, value any, r *web.Request) bool {
		return key == "password" || key == "password_confirmation"
	})
})
```

The same can be set in `.env` with `XSS_PROTECTION_SKIP_PATHS`, `XSS_PROTECTION_SKIP_ROUTES` (route names) and
`XSS_PROTECTION_SKIP_KEYS`. Passwords are not special: skip them, since a password such as `x<y` would be found and removed.

### Terminate and event

```go
event.Listen(func(ctx context.Context, e xssprotection.MaliciousInputFound) error {
	slog.WarnContext(ctx, "Malicious input.", "keys", e.SanitizedKeys, "ip", e.Request.IP())
	return nil
})
```

`MaliciousInputFound` carries `SanitizedKeys` (sorted dot paths), `Original` (the value each key had) and `Request`.
It is dispatched before a request is terminated. With `XSS_PROTECTION_TERMINATE=true` the response is 403
`Malicious input found.` and the handler does not run.

### Helpers

```go
text, found := xssprotection.Clean(ctx, userText)       // one string
clean, result := xssprotection.CleanMap(ctx, decodedJSON) // result.Keys, result.Original
p := xssprotection.From(ctx)                              // the *Protector
```

`From` panics when the package is not installed, like `laravel.ServicesOf`.

## Configuration

Settings come from `.env` (see [.env.example](.env.example)) and can be changed in code with the function given to
`New`. `Register` returns an error, so the application refuses to start, when a setting is invalid.

| Variable | Default | Meaning |
| --- | --- | --- |
| `XSS_PROTECTION_ALLOW_FILE_UPLOADS` | `true` | When `false`, a request that uploads a file gets 403. |
| `XSS_PROTECTION_ALLOW_BLADE_ECHOES` | `false` | Leave `{{ $x }}`, `{!! $x !!}` and `{{{ $x }}}` in the input. |
| `XSS_PROTECTION_COMPLETELY_REPLACE` | `true` | A malicious value becomes `nil`; `false` keeps the cleaned text. |
| `XSS_PROTECTION_TERMINATE` | `false` | Answer a request with malicious input with 403. |
| `XSS_PROTECTION_DISPATCH_EVENT` | `false` | Dispatch `MaliciousInputFound`. |
| `XSS_PROTECTION_GLOBAL` | `false` | Add the middleware to the web and API stacks. |
| `XSS_PROTECTION_PROFILE` | unset | purifier profile: `default`, `strict`, `comment`, `rich-text`, `text`. |
| `XSS_PROTECTION_EVIL_TAGS` | unset | Tags removed on top of the profile, comma separated. |
| `XSS_PROTECTION_EVIL_ATTRIBUTES` | unset | Attributes removed from every tag, comma separated. |
| `XSS_PROTECTION_SKIP_KEYS` | unset | Keys never cleaned (dot paths, `*` wildcards). |
| `XSS_PROTECTION_SKIP_PATHS` | unset | Request paths skipped (`admin/*`). |
| `XSS_PROTECTION_SKIP_ROUTES` | unset | Route names skipped (`webhooks.*`). |
| `XSS_PROTECTION_UPLOAD_PEEK_BYTES` | `1048576` | How much of a multipart body is read to look for files. |

In code, `Config` also has `BladeEchoTags` (the echo delimiters), `SkipWhen` and `SkipKeyWhen`.

## Differences from the PHP package

- Engine: the purifier (allow-list) instead of `voku/anti-xss` (deny-list). Output differs in detail; the guarantees
  are the same kind: scripts, handlers and `javascript:` URLs go.
- Uploaded files are not part of Laravel Go's input, so they cannot be replaced by `null`. With uploads not allowed the
  request is rejected with 403. Files that start after the first `XSS_PROTECTION_UPLOAD_PEEK_BYTES` bytes of the body are
  not seen.
- The event carries the original values of the malicious keys, not a clone of the whole request.
- Skip callbacks and keys are set on the package, not in static properties, so tests do not need to clear them.
- Not done: `anti_xss.replacement` (text substituted for removed content). A configuration file with `vendor:publish`
  does not apply; settings come from `.env`.

## Coverage

About 90% of the PHP package, counting the features that apply to Go.

| PHP package feature | Status |
| --- | --- |
| `XssCleanInput` middleware cleaning request input | Done: `CleanInput`, query, JSON and form bodies, nested |
| Service provider, config file, package registration | Done: `Package`, `XSS_PROTECTION_*` variables, `Config` |
| `skipWhen`, `skipKeyWhen`, `$exceptKeys` | Done: `Config.SkipWhen`, `Config.SkipKeyWhen`, `Except`, `SKIP_KEYS`, plus skip paths and routes |
| `middleware.allow_file_uploads` | Partly: uploads are rejected with 403, not nulled (framework difference) |
| `middleware.allow_blade_echoes`, `blade_echo_tags` | Done |
| `middleware.completely_replace_malicious_input` | Done |
| `middleware.terminate_request_on_malicious_input` | Done: 403 |
| `middleware.dispatch_event_on_malicious_input`, `MaliciousInputFound` | Done, with original values instead of a request clone |
| `anti_xss.evil.tags`, `anti_xss.evil.attributes` | Done |
| `anti_xss.replacement` | Not done |
| Invisible character removal | Done |
| `vendor:publish` of the config | Not applicable |

## Testing

Tests run the real package through `laraveltest`: the environment settings and their errors, JSON, form and query
input, partial and complete replacement, Blade echoes, terminate, the event (with `eventtest`), skip functions, keys,
paths and routes, uploads and global registration. To check input handling in your own tests, install the package as
in `bootstrap/app.go` and post to your route.

## License

MIT. See NOTICE for the original package's license.
