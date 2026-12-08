# laravelgo/purifier

HTML sanitizing for [Laravel Go](https://laravel.com/go). A thin adapter over the framework-independent
[purifier](../../purifier) core module, which wraps [`bluemonday`](https://github.com/microcosm-cc/bluemonday). It is
the Laravel Go counterpart of the PHP packages [`mews/purifier`](https://github.com/mewebstudio/Purifier) and
[`stevebauman/purify`](https://github.com/stevebauman/purify). Part of OzSuite for Go.

This is a community package, not an official Laravel package. Laravel Go is pre-1.0, so its API may change; all
framework code lives in this module, the core does not depend on it.

The sanitizing is done by `bluemonday`. What this module adds on top of the core is the integration: settings from
`.env`, a service you reach with the context, a `purify` template function, a middleware that cleans chosen request
fields, a validation rule and helpers for form structs and model hooks.

## Install

```shell
go get github.com/ozkanozcan/ozsuite-go/laravelgo/purifier
```

Requires Go 1.27 and Laravel Go v0.1.0 or newer; tested with v0.3.0. List the package in `bootstrap/app.go`:

```go
import (
	laravel "go.laravel.com"

	"github.com/ozkanozcan/ozsuite-go/laravelgo/purifier"
)

func Options() laravel.Options {
	return laravel.Options{
		Packages: []laravel.Package{purifier.New()},
	}
}
```

`purifier.New` accepts functions that change the settings after they are read from the environment. This is where
profiles are added, because profiles are code, not environment:

```go
purifier.New(func(cfg *purifier.Config) {
	cfg.AddProfile("blog", purifier.RichText().
		AddTags("mark").
		Classes("code", "language-go", "language-php").
		Target(purifier.TargetBlank).
		MaxLength(50_000))
})
```

### Link rel

`purifier.Profile` is the core type, so its link `rel` settings work in `AddProfile` like any other: a `rel` value for
external links only, and author `rel` tokens that survive an allow list. They are profile data, so there are no
environment variables for them. Read the host list from your own config if it differs per deployment.

```go
purifier.New(func(cfg *purifier.Config) {
	cfg.AddProfile("blog", purifier.RichText().
		ExternalLinkRel("noopener").
		InternalHosts("example.com", "www.example.com").
		KeepRel("nofollow", "ugc", "sponsored"))
	cfg.Profile = "blog"
})
```

With this profile `<a href="https://other.test/" rel="UGC me">` becomes `rel="noopener ugc"`, while links to
`example.com`, relative links, `mailto:` and `tel:` links get no `rel` from the profile. `PURIFIER_NOFOLLOW` still adds
`nofollow` to every link, and a link with `target="_blank"` always gets `noopener`. The core README has the rules
(what is internal, how the `href` is read, the order of the tokens). These methods need core `v0.1.1`.

## Configuration

Put the settings in `.env` (see [.env.example](.env.example)). `Register` returns an error, so the application refuses
to start, when a setting is invalid or `PURIFIER_PROFILE` names a profile that does not exist.

| Variable | Default | Meaning |
| --- | --- | --- |
| `PURIFIER_PROFILE` | `default` | The profile `purifier.Clean` and the `purify` function use. |
| `PURIFIER_MODE` | unset | `strip` or `escape` for every profile. Unset keeps each profile's own mode. |
| `PURIFIER_NOFOLLOW` | `false` | Add `rel="nofollow"` to links in every profile. |
| `PURIFIER_MAX_LENGTH` | unset | Limit every profile to this many characters of markup. |

The presets are `default`, `strict`, `comment`, `rich-text` and `text`. The core README lists what each allows and
everything a `Profile` can be told.

## Cleaning

```go
safe := purifier.Clean(ctx, html)                       // default profile
post, err := purifier.CleanWith(ctx, html, "rich-text") // named profile, error for an unknown name

p := purifier.From(ctx) // the *Purifier, with CleanBytes, CleanSlice, CleanMap, CleanAny, CleanStruct, ...
```

`From` panics when the package is not installed, like `laravel.ServicesOf`. `ctx` can be a `*web.Request`, a job's
context or any context of the application.

## Templates

The package adds a `purify` function to every view. Its result is marked as safe HTML, so `html/template` does not
escape it again:

```html
{{purify .Post.Body}}
{{purify .Comment.Body "comment"}}
```

It accepts a string, a `template.HTML`, a byte slice or a string pointer. An unknown profile name fails the render.
Clean on output when the stored value is not trusted, or clean on input and use `purify` anyway: cleaning the same
string twice gives the same result.

## Request input

`purifier.CleanInput` is a middleware that cleans the listed fields of the query and the body before the handler reads
them. It works on the dot keys that Laravel Go uses for nested input, and a `*` segment matches any key or list index:

```go
route.Post("/posts", posts.Store).Middleware(purifier.CleanInput{
	Fields:  []string{"body", "comments.*.text"},
	Profile: "rich-text", // empty means the default profile
})
```

It uses the request's `Transform`, so it does not force the body to load and is safe on any route. Only string values
are cleaned. Fields must be listed on purpose: cleaning every value would change passwords and tokens, so an empty list
is a server error (`purifier.ErrNoFields`), as is an unknown profile.

For a form struct, tag the fields and clean after validation:

```go
type StorePost struct {
	Title string `json:"title" purify:"text"`
	Body  string `json:"body" purify:"rich-text"`
}

form, err := r.Validate[StorePost]()
if err != nil {
	return web.Fail(err)
}
if err := purifier.CleanStruct(r, &form); err != nil {
	return web.Fail(err)
}
```

## Validation

`purifier.NoHTML{}` is a rule: the field must not contain HTML markup. Plain text with `<`, `>` and `&` is fine, so
`Tom & Jerry` and `1 < 2` pass while `<b>x</b>` does not. Like Laravel's own optional rules it accepts an empty value;
combine it with `rule.Required` when the field is mandatory.

```go
rule.Field(&f.Name, rule.Required, purifier.NoHTML{})
```

## Models

Laravel Go models have hooks instead of attribute casts. Clean in `Creating` and `Updating`:

```go
type Article struct {
	ID    int64  `json:"id"`
	Title string `json:"title" purify:"text"`
	Body  string `json:"body" purify:"rich-text"`
}

func (a *Article) Creating(ctx context.Context) error {
	return purifier.CleanStruct(ctx, a)
}

func (a *Article) Updating(ctx context.Context, values db.Values) error {
	return purifier.CleanValues(ctx, values, "body") // or CleanValuesWith(ctx, values, "rich-text", "body")
}
```

`CleanValues` cleans the named string values of the map in place and leaves other fields alone.

## Error handling

The adapter re-exports the core sentinels: `ErrUnknownProfile` (the error is a `*ProfileError` with the name),
`ErrInvalidConfig`, `ErrInvalidTarget` and `ErrUnsupportedField`. Match them with `errors.Is`. Cleaning itself never
fails. The core README describes each one.

## Coverage

What of `mews/purifier` and `stevebauman/purify` this module covers. See the core README for the sanitizer settings.

| PHP package feature | Status |
| --- | --- |
| Service provider, config file, default set | Supported: `Package`, `PURIFIER_*` variables, profiles added in `New` |
| Facade `Purifier::clean`, `Purify::clean`, `clean()` helper | Supported as `purifier.Clean(ctx, html)` and `From(ctx)` |
| `Purify::config('name')` | Supported as `purifier.CleanWith(ctx, html, "name")` |
| Blade `{!! clean($x) !!}` | Supported as `{{purify .X}}` |
| Eloquent casts `CleanHtml`, `CleanHtmlInput`, `CleanHtmlOutput`, `PurifyHtmlOnGet`, `PurifyHtmlOnSet` | Replaced by the `purify` struct tag with `CleanStruct`, and `CleanValues`, in model hooks. Write-side only: there is no cast on read, use the template function |
| Request input cleaning | Supported: `CleanInput` middleware, `CleanStruct` |
| Validation | `NoHTML` rule (extra) |
| Config file with HTMLPurifier directives | Profiles are Go code. `purifier.ParseAllowed` reads `HTML.Allowed` strings. Other directives map as listed in the core README, and AutoFormat, custom HTML definitions, YouTube and iframe filters and the serializer cache are not supported |
| `php artisan vendor:publish` config | Not applicable. Settings come from `.env` and `New` |

## Testing

Tests run the real package through `laraveltest`: the environment settings and their errors, the service, the template
function with an XSS sample, the middleware on JSON, form and query input, the rule and the model helpers. To check
cleaning in your own tests, install the package as in `bootstrap/app.go` and use `purifier.Clean(client.Context(), html)`.

## License

MIT.
