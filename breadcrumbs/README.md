# breadcrumbs

Breadcrumbs for Go: define named breadcrumbs with parents and parameters, generate the trail of a page and render it
as Bootstrap 5 or Tailwind HTML and as a schema.org JSON-LD `BreadcrumbList`. Part of OzSuite for Go.

It corresponds to the PHP package [`diglactic/laravel-breadcrumbs`](https://github.com/diglactic/laravel-breadcrumbs)
(and to the Rust crate `laravel-breadcrumbs`). This is a community package, not an official Laravel package. The core
needs only the standard library; for Laravel Go use [laravelgo/breadcrumbs](../laravelgo/breadcrumbs).

**Laravel Go compatibility:** the adapter module [laravelgo/breadcrumbs](../laravelgo/breadcrumbs) requires Laravel Go v0.3.0
since v0.1.1.

## Install

```shell
go get github.com/ozkanozcan/ozsuite-go/breadcrumbs
```

## Usage

There is no global registry. Create a `Registry`, define breadcrumbs on it and pass it where you need it:

```go
reg := breadcrumbs.NewRegistry()

_ = reg.Define("home", func(b *breadcrumbs.Builder, _ breadcrumbs.Params) {
	b.Push("Home", "/")
})
_ = reg.Define("blog", func(b *breadcrumbs.Builder, _ breadcrumbs.Params) {
	b.Parent("home")
	b.Push("Blog", "/blog")
})
_ = reg.Define("post", func(b *breadcrumbs.Builder, p breadcrumbs.Params) {
	id, _ := p.Int("post")
	title, _ := p.String("title")

	b.Parent("blog")
	b.Push(title, fmt.Sprintf("/blog/%d", id))
})

trail, err := reg.Generate(ctx, "post", breadcrumbs.Params{"post": 7, "title": "Hello"})
```

In a definition:

| Call | Does |
| --- | --- |
| `b.Parent(name)` / `b.ParentWith(name, params)` | Starts with another breadcrumb. Call it before the `Push` calls. |
| `b.Push(title, url)` | Adds a link. |
| `b.PushTitle(title)` | Adds a crumb without a link, usually the current page. |
| `b.PushURL(title, url, err)` | Like `Push`, for a URL generator that returns `(string, error)`. |
| `b.Data(key, value)` | Attaches data to the last crumb, for custom templates. |
| `b.Fail(err)` | Gives up with an error. |
| `b.Context()` | The context passed to `Generate`, for URL generation. |

`Params` is a `map[string]any` with `String`, `Int`, `Bool`, `Has` and `Get`. A string such as `"5"` converts with
`Int`, which is how route parameters arrive. Re-defining a name replaces it. The registry is safe for concurrent use.

## Rendering

```go
html := trail.HTML(breadcrumbs.HTMLOptions{})                                   // Bootstrap 5
html = trail.HTML(breadcrumbs.HTMLOptions{Style: breadcrumbs.StyleTailwind, LinkCurrent: true, AriaLabel: "You are here"})
script := trail.JSONLDScript("https://example.com")                             // <script type="application/ld+json">
list := trail.JSONLD("https://example.com")                                     // BreadcrumbList value
```

Bootstrap 5 output is `nav > ol.breadcrumb > li.breadcrumb-item` with `active` and `aria-current="page"` on the last
item. Tailwind output follows Flowbite's breadcrumb with chevron separators. `Trail` marshals as a JSON array of
`Crumb` values, so you can also build your own template or an API response from it. `ParseStyle` reads a style name.

Titles and URLs are HTML-escaped, URLs other than relative, `http`, `https`, `mailto` and `tel` are not linked, and the
JSON-LD script escapes `<`, `>` and `&` so a title cannot close it. JSON-LD relative URLs become absolute with the
base URL you pass.

## Errors

All errors work with `errors.Is`: `ErrNotDefined` (unknown name or parent), `ErrTooDeep` (a parent loop or more than
`MaxDepth` levels), `ErrDefinition` (a definition failed; the cause is wrapped too), `ErrInvalidDefinition` (empty name
or nil function in `Define`), `ErrUnknownStyle` and `ErrUnbound` (returned by routing integrations when the current
route has no breadcrumb).

## Coverage compared with diglactic/laravel-breadcrumbs

Covered: named definitions, parents, parameters, trail generation, Bootstrap 5 and Tailwind views, JSON-LD, custom
data per crumb, the current-page-as-text behavior. Not covered: Laravel's route-model binding, `Breadcrumbs::for`
with a facade, custom Blade views (render your own template from `Trail`), and the "before" callback. Routing and
view integration live in the Laravel Go adapter.

## Testing

```shell
go test -race ./...
```

Everything is pure and needs no network.

## Support and custom work

This package is built and maintained by [Özkan Özcan](https://ozkanozcan.com). See it running in the
[live demo](https://godemo.ozkanozcan.com).

Need a fix sooner, a custom feature, a port of another Laravel package, or a project moved to Laravel Go?
[Hire me](https://ozkanozcan.com/laravel-rust/?utm_source=github&utm_medium=readme&utm_campaign=ozsuite-go-breadcrumbs): I reply within one working day.

## License

MIT.
