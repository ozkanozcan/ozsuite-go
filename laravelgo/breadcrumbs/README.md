# laravelgo/breadcrumbs

Breadcrumbs for [Laravel Go](https://laravel.com/go): define named breadcrumbs with parents and parameters, get the
trail of the current route, render it in views as Bootstrap 5 or Tailwind HTML and as JSON-LD, or share it with
Inertia pages. A thin adapter over the framework-independent [breadcrumbs](../../breadcrumbs) core module. Part of
OzSuite for Go.

It corresponds to the PHP package [`diglactic/laravel-breadcrumbs`](https://github.com/diglactic/laravel-breadcrumbs).
This is a community package, not an official Laravel package. Laravel Go is pre-1.0, so its API may change; all
framework code lives in this module, the core does not depend on it.

## Install

```shell
go get github.com/ozkanozcan/ozsuite-go/laravelgo/breadcrumbs
```

Requires Go 1.27 and Laravel Go v0.1.0 or newer; tested with v0.3.0.

## Define breadcrumbs

Write a function that adds your breadcrumbs to a registry (diglactic's `routes/breadcrumbs.php`), and list the
package in `bootstrap/app.go`:

```go
// app/breadcrumbs/breadcrumbs.go
package breadcrumbs

import (
	"github.com/ozkanozcan/ozsuite-go/laravelgo/breadcrumbs"
)

func Define(reg *breadcrumbs.Registry) error {
	steps := map[string]breadcrumbs.Definition{
		"home": func(b *breadcrumbs.Builder, _ breadcrumbs.Params) {
			breadcrumbs.PushRoute(b, "Home", "home")
		},
		"posts.index": func(b *breadcrumbs.Builder, _ breadcrumbs.Params) {
			b.Parent("home")
			breadcrumbs.PushRoute(b, "Blog", "posts.index")
		},
		"posts.show": func(b *breadcrumbs.Builder, p breadcrumbs.Params) {
			b.Parent("posts.index")
			b.PushTitle("Post " + p["post"].(string)) // route parameters arrive as strings
		},
	}
	for name, def := range steps {
		if err := reg.Define(name, def); err != nil {
			return err
		}
	}

	return nil
}
```

```go
// bootstrap/app.go
Packages: []laravel.Package{breadcrumbs.New(appbreadcrumbs.Define)},
```

`breadcrumbs.New(define, configure...)` takes your define function (it may be `nil`) and optional functions that
change the settings after they are read from the environment:

```go
breadcrumbs.New(Define, func(cfg *breadcrumbs.Config) { cfg.Style = "tailwind" })
```

In a definition `b.Parent(name)` starts with another breadcrumb, `b.Push(title, url)` adds a link, `b.PushTitle(title)`
adds a crumb without a link (usually the current page), `breadcrumbs.PushRoute(b, title, routeName, params...)` links to
a named route (URLs come from the `urls` package, so they follow the request's host, or `APP_URL` outside a request),
and `b.Data(key, value)` attaches data for custom templates. `b.ParentWith(name, params)` passes parameters to the
parent. See the [core README](../../breadcrumbs/README.md) for the full builder.

## Which breadcrumb a route gets

Laravel Go routes have names, so a route's breadcrumb is, in this order:

1. the breadcrumb bound to the route's name with `reg.Bind("articles.show", "post")`,
2. the breadcrumb with the same name as the route (`posts.show` above), which is what diglactic does,
3. the breadcrumb bound to the route's path pattern with `reg.Bind("/legacy/{post}", "post")`, for routes without a name.

The route's path parameters (`{post}`, `{post:slug}`, `{year?}`) become the breadcrumb's `Params`, as strings; use
`p.Int("post")` to convert. To use data you loaded in the handler, generate the trail yourself:

```go
trail, err := breadcrumbs.From(r).Generate(r, "post", breadcrumbs.Params{"post": post.ID, "title": post.Title})
```

A route without a breadcrumb has an empty trail, or fails with `ErrUnbound` when `BREADCRUMBS_STRICT=true`.

## Render in a view

The package adds functions to every view. They render the trail of the route the request matched, in the configured
style, and the output is already HTML-safe:

```html
<head>{{breadcrumbsJsonLd}}</head>
<main>
    {{breadcrumbs}}
    {{/* per call: style, link the current page, aria-label ("" keeps the configured value) */}}
    {{breadcrumbsWith "tailwind" true "You are here"}}
    {{range breadcrumbsTrail}}<a href="{{.URL}}">{{.Title}}</a>{{end}}
</main>
```

A small `web` middleware, added by the package, gives the functions access to the request, because a view function
receives only a context. Pages outside the `web` group have an empty trail. JSON-LD URLs are absolute, built with the
scheme and host of the request.

## Share with Inertia

`breadcrumbs.Share` is an `inertia.Middleware` `Share` function that adds the trail as the `breadcrumbs` prop, an
array of `{title, url, data}` objects (`url` is missing on the current page):

```go
m.Web.Append(inertia.Middleware{Share: breadcrumbs.Share})
```

To share more props, call it from your own function and merge the result:

```go
func share(r *web.Request) (inertia.Props, error) {
	props, err := breadcrumbs.Share(r)
	if err != nil {
		return nil, err
	}
	props["name"] = config.From(r).App.Name

	return props, nil
}
```

```ts
type Crumb = { title: string; url?: string; data?: Record<string, unknown> };
```

## Configuration

Put the settings in `.env` (see [.env.example](.env.example)). All are optional.

| Variable | Default | Meaning |
| --- | --- | --- |
| `BREADCRUMBS_STYLE` | `bootstrap5` | `bootstrap5` or `tailwind`. An unknown value stops the application from starting. |
| `BREADCRUMBS_LINK_CURRENT` | `false` | Link the last crumb too. |
| `BREADCRUMBS_ARIA_LABEL` | `breadcrumb` | `aria-label` of the `<nav>`. |
| `BREADCRUMBS_STRICT` | `false` | Fail when the current route has no breadcrumb. |

## Using the registry directly

```go
m := breadcrumbs.From(ctx)             // panics when the package is not installed, like laravel.ServicesOf
trail, err := m.Current(r)             // the trail of the matched route
trail, err = m.Generate(ctx, "post", breadcrumbs.Params{"post": 7})
html, err := m.HTML(r)                 // template.HTML
m.Registry().Define("late", def)       // definitions can be added at any time
```

The adapter re-exports `Registry`, `Builder`, `Definition`, `Params`, `Trail`, `Crumb`, `Style`, `HTMLOptions`,
`BreadcrumbList` and the error sentinels `ErrNotDefined`, `ErrUnbound`, `ErrTooDeep`, `ErrDefinition`,
`ErrInvalidDefinition` and `ErrUnknownStyle`.

## Coverage compared with diglactic/laravel-breadcrumbs

Covered: named definitions, parents, parameters, the current route's trail, Bootstrap 5 and Tailwind output, JSON-LD,
custom crumb data, strict mode (diglactic throws on missing breadcrumbs unless turned off; here it is off by default),
view functions and Inertia sharing. Not covered: implicit route-model binding of breadcrumb parameters (read the data in
your handler and call `Generate`), custom view files per style (render `breadcrumbsTrail` in your own template), the
"before"/"after" callbacks and per-route `breadcrumbs(...)` macros.

## Testing

Tests run the real package through `laraveltest`:

```go
client := laraveltest.New(t, laravel.Options{
	Packages: []laravel.Package{breadcrumbs.New(Define)},
	Views:    views,
	Routes:   laravel.Routes{Web: routes},
})
client.Get("/posts/7").AssertOK().AssertSee(`aria-current="page">Post 7</li>`)
```

## License

MIT.
