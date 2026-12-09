# flash

Flash notifications for Go: `success`, `error`, `warning` and `info` messages, overlay modals, alerts that must be
dismissed, several messages in one request, rendered as Bootstrap HTML for the next page. Standard library only, no
framework and no session needed. Part of OzSuite for Go. It is the Go counterpart of the `laravel-flash` Rust crate.

For Laravel Go (the session, template functions and middleware) use the adapter module, see
[laravelgo/flash](../laravelgo/flash). This is a community package, not an official Laravel package.

**PHP counterpart:** [laracasts/flash](https://github.com/laracasts/flash). This module covers its notifier, the
message object, the store interface and the HTML of its two views. The session store and the `flash::message` view
are in the Laravel Go adapter.

**Laravel Go compatibility:** the adapter module [laravelgo/flash](../laravelgo/flash) requires Laravel Go v0.3.0
since v0.1.1.

## Install

```shell
go get github.com/ozkanozcan/ozsuite-go/flash
```

Requires Go 1.24 or newer.

## Usage

```go
store := flash.NewMemoryStore() // a session in a real application
n := flash.New(store)

n.Message("Message 1")
n.Error("Sorry! Please try again.").Important()
n.Overlay("You are now a member!", "Yay")

store.NextRequest() // the next request sees all three

html := flash.Render(store.Pending(), flash.DefaultHTMLOptions())

store.NextRequest() // and then they are gone
```

The adding methods start a new message; the modifiers change the message added last.

| PHP | Go |
| --- | --- |
| `flash('Message')` | `n.Message("Message")` |
| `flash()->info('Message')` | `n.Info("Message")` |
| `flash()->success('Message')` | `n.Success("Message")` |
| `flash()->warning('Message')` | `n.Warning("Message")` |
| `flash()->error('Message')` | `n.Error("Message")` (the level is `danger`) |
| `flash('Message')->success()` | `n.Message("Message").Level(flash.LevelSuccess)` |
| `flash()->overlay('Modal Message', 'Modal Title')` | `n.Overlay("Modal Message", "Modal Title")` |
| `flash('Message')->overlay()` | `n.Message("Message").AsOverlay("Notice")` |
| `flash('Message')->important()` | `n.Message("Message").Important()` |
| `flash('Message')->error()->important()` | `n.Error("Message").Important()` |
| `flash()->clear()` | `n.Clear()` |

`n.Clear()` removes every notification, the ones flashed in this request and the ones the previous request left for
this page. In PHP it only emptied the notifier's own list.

### The message

`flash.Message` has the fields of the PHP object, in the struct and in the JSON: `Message`, `Level`, `Title`,
`Important` and `Overlay`. `Level` is `LevelInfo`, `LevelSuccess`, `LevelWarning` or `LevelDanger`; any other string
works for a theme with its own `alert-*` class. An overlay without a title is titled `Notice`.

### The store

`flash.Store` is the counterpart of `SessionStore`. It holds one list that lives for the current and the next
request:

```go
type Store interface {
	Flash(messages []Message) // replace the list flashed for the next request
	Queued() []Message        // flashed during this request
	Pending() []Message       // what a view shows now
	Forget()
}
```

`flash.MemoryStore` implements it for tests and for programs without a session; `NextRequest` ages the data the
way a session does. A notifier starts with `Queued()`, so two notifiers over one store add to one list.

## Rendering

`flash.Render(messages, opts)` and `Message.Render(opts)` produce the markup of the PHP `flash::message` and
`flash::modal` views. `HTMLOptions.Style` is `StyleBootstrap3` (the markup of the PHP package, the default) or
`StyleBootstrap5` (`btn-close`, `data-bs-dismiss`); `ModalClass` is the extra class of the modal (`flash-modal` in
`DefaultHTMLOptions`).

**Escaping.** The PHP view prints the message unescaped. This module escapes the message, the title and the level.
A message you write yourself that carries markup, such as a link, opts in with `AsHTML()`:

```go
n.Message(`Read the <a href="/terms">terms</a>.`).AsHTML()
```

The title is always escaped. Never use `AsHTML` for user input.

## Coverage of laracasts/flash

| PHP package | Here |
| --- | --- |
| `flash()`, `info`, `success`, `warning`, `error`, `message` | Done |
| `overlay` with a title, `important`, chaining messages, `clear` | Done (`Clear` also drops pending messages) |
| Session key `flash_notification`, message fields | Done (`flash.SessionKey`) |
| `flash::message` and `flash::modal` views | Done as `Render`, Bootstrap 3 and 5 |
| Messages printed unescaped | Changed: escaped, `AsHTML` opts in |
| `Flash` facade, `Macroable` macros | Not applicable |
| `vendor:publish` of the views | Not applicable: use `Pending` and your own template |
| `ArrayAccess` on the message | Not applicable: exported fields |

## Error handling

`flash.ParseStyle` returns an error that wraps `flash.ErrUnknownStyle` for a style that is neither `bootstrap3` nor
`bootstrap5`. Nothing else in this module returns an error.

## Testing

```shell
go test ./...
```

The tests need no network or database.

## Support and custom work

This package is built and maintained by [Özkan Özcan](https://ozkanozcan.com). See it running in the
[live demo](https://godemo.ozkanozcan.com).

Need a fix sooner, a custom feature, a port of another Laravel package, or a project moved to Laravel Go?
[Hire me](https://ozkanozcan.com/laravel-rust/?utm_source=github&utm_medium=readme&utm_campaign=ozsuite-go-flash): I reply within one working day.

## License

MIT. See [LICENSE](LICENSE). The API mirrors `laracasts/flash` (MIT, per its `composer.json`); no code was copied.
