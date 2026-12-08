# laravelgo/flash

Flash notifications for [Laravel Go](https://laravel.com/go): flash `success`, `error`, `warning` and `info`
messages, overlay modals and alerts that must be dismissed from a handler, and show them on the next page with one
template function. A thin adapter over the framework-independent [flash](../../flash) core module. Part of OzSuite
for Go.

This is a community package, not an official Laravel package. Laravel Go is pre-1.0, so its API may change; all
framework code lives in this module, the core does not depend on it.

**PHP counterpart:** [laracasts/flash](https://github.com/laracasts/flash). Covered: `flash()` with the four levels,
overlays with a title, important alerts, several messages in one request, `clear`, the `flash_notification` session
key, the message fields, and the markup of the `flash::message` and `flash::modal` views (Bootstrap 3, and Bootstrap
5 as an option). Not covered: the `Flash` facade and macros, publishing the views (render your own with
`flashMessages`). Changed on purpose: messages are escaped unless marked `AsHTML()`.

## Install

```shell
go get github.com/ozkanozcan/ozsuite-go/laravelgo/flash
```

Requires Go 1.27 and Laravel Go v0.1.0 or newer; tested with v0.3.0. List the package in `bootstrap/app.go`:

```go
import (
	laravel "go.laravel.com"

	"github.com/ozkanozcan/ozsuite-go/laravelgo/flash"
)

func Options() laravel.Options {
	return laravel.Options{
		Packages: []laravel.Package{flash.New()},
	}
}
```

`flash.New` accepts functions that change the settings after they are read from the environment:

```go
flash.New(func(c *flash.Config) { c.Style = "bootstrap5" })
```

The package adds a middleware to the `web` group, so every request there has one notifier and the handler, the
middleware after it and the views all work on the same list.

## Flash in a handler

```go
func Store(r *web.Request) *web.Response {
	// Create the post...
	flash.For(r).Success("Welcome Aboard!")

	return web.Redirect("/posts")
}
```

`flash.For(r)` returns the request's notifier. The adding methods start a new message; the modifiers change the
message added last. Every method returns the notifier.

| PHP | Go |
| --- | --- |
| `flash('Message')` | `flash.For(r).Message("Message")` |
| `flash()->info('Message')` | `.Info("Message")` |
| `flash()->success('Message')` | `.Success("Message")` |
| `flash()->warning('Message')` | `.Warning("Message")` |
| `flash()->error('Message')` | `.Error("Message")` (the level is `danger`) |
| `flash('Message')->success()` | `.Message("Message").Level(flash.LevelSuccess)` |
| `flash()->overlay('Modal Message', 'Modal Title')` | `.Overlay("Modal Message", "Modal Title")` |
| `flash('Message')->overlay()` | `.Message("Message").AsOverlay("Notice")` |
| `flash('Message')->important()` | `.Message("Message").Important()` |
| `flash('Message')->error()->important()` | `.Error("Message").Important()` |
| `flash()->clear()` | `.Clear()` |

```go
n := flash.For(r)
n.Message("Message 1")
n.Error("Sorry! Please try again.").Important()
n.Overlay("You are now a member!", "Yay")
```

The next page shows three messages. The messages are session flash data: they are there for the rest of the request
and for the whole next one, and Laravel removes them after that. `Clear` removes every notification, the ones
flashed in this request and the ones the previous request left for this page.

`flash.For` panics on a route without a session, as `r.Session()` does; only routes in the `web` group have one.

## Show the messages

```html
<div class="container">
    {{flashMessage}}

    <p>Welcome to my website...</p>
</div>
```

`flashMessage` is the counterpart of `@include('flash::message')`. It prints the pending messages as alerts and
modals and then forgets them, as the PHP view does, so a second call in the same page prints nothing.
`flashMessageWith "bootstrap5"` picks the style for one call. On a page outside the `web` group both print nothing.

The markup of the PHP views is Bootstrap 3 (`close`, `data-dismiss`), so that is the default. For Bootstrap 4 and 5
(`btn-close`, `data-bs-dismiss`) set `FLASH_STYLE=bootstrap5`. As in PHP, the page needs the Bootstrap JavaScript for
the close buttons and the modal, and `$('#flash-overlay-modal').modal()` to open an overlay.

**Escaping.** The PHP view prints the message unescaped. This package escapes the message, the title and the level.
A message you write yourself that carries markup, such as a link, opts in with `AsHTML()`:

```go
flash.For(r).Message(`Read the <a href="/terms">terms</a>.`).AsHTML()
```

The title is always escaped. Never use `AsHTML` for user input.

### Custom rendering

`flashMessages` returns the pending messages as a list and does not consume them:

```html
{{range flashMessages}}
    <div class="toast toast-{{.Level}}">{{.Title}} {{.Message}}</div>
{{end}}
```

In Go code, `flash.Pending(r)` returns the same list, and `flash.Render(messages, opts)` renders any list as the
bundled HTML.

## Configuration

Put the settings in `.env` (see [.env.example](.env.example)). `Register` returns an error, so the application
refuses to start, when `FLASH_STYLE` is unknown. The names are the same as in the Rust crate.

| Variable | Default | Meaning |
| --- | --- | --- |
| `FLASH_STYLE` | `bootstrap3` | `bootstrap3` (the PHP markup) or `bootstrap5`. |
| `FLASH_MODAL_CLASS` | `flash-modal` | Extra class of the overlay modal. |

## Without a request

`flash.NewNotifier(store)` works over any `flash.Store`: `flash.NewMemoryStore()` in tests, or your own store (a
cookie, a cache). `flash.NewSessionStore(sess)` is the store over a Laravel Go session. Inside a handler use
`flash.For(r)`, which shares one store for the whole request.

## Error handling

The core error is re-exported for `errors.Is`: `flash.ErrUnknownStyle` (from `Register` for a bad `FLASH_STYLE`, and
from the `flashMessageWith` template function, which fails the render with a 500).

## Testing

The package tests run an application with `laraveltest`: a message flashed by one request appears on the next page
and is gone after that. No external service is used.

```shell
go test ./...
```

In your own tests, list `flash.New()` in `Packages`. The test client follows redirects, which shows the flashed
message on the page behind the redirect; call `WithoutRedirects()` to look at the redirect itself first.

## Support and custom work

This package is built and maintained by [Özkan Özcan](https://ozkanozcan.com). See it running in the
[live demo](https://godemo.ozkanozcan.com).

Need a fix sooner, a custom feature, a port of another Laravel package, or a project moved to Laravel Go?
[Hire me](https://ozkanozcan.com/laravel-rust/?utm_source=github&utm_medium=readme&utm_campaign=ozsuite-go-flash): I reply within one working day.

## License

MIT. See [LICENSE](LICENSE).
