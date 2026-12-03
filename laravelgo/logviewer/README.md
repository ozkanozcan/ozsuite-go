# laravelgo/logviewer

A log viewer for [Laravel Go](https://laravel.com/go): a route and an HTML page that list the log files and their parsed
entries (level, date, environment, message, stack trace), with search, a level filter, paging, and download, clean and
delete actions. A thin adapter over the framework-independent [logviewer](../../logviewer) core module. Part of OzSuite
for Go.

Laravel Go counterpart of [`rap2hpoutre/laravel-log-viewer`](https://github.com/rap2hpoutre/laravel-log-viewer)
(credit to rap2hpoutre and its contributors).

A community package, not an official Laravel package. Laravel Go is pre-1.0, so its API may change; all framework code
lives in this module.

## Install

```shell
go get github.com/ozkanozcan/ozsuite-go/laravelgo/logviewer
```

Requires Go 1.27 and Laravel Go v0.1.0. List the package in `bootstrap/app.go`:

```go
import (
	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/web"

	"github.com/ozkanozcan/ozsuite-go/laravelgo/logviewer"
)

func Options() laravel.Options {
	return laravel.Options{
		Packages: []laravel.Package{
			logviewer.New(func(cfg *logviewer.Config) {
				cfg.Middleware = []web.Middleware{auth.Authenticate{}, logviewer.Authorize(isAdmin)}
			}),
		},
	}
}
```

Open `/log-viewer`. Reach the `Viewer` from any context with `logviewer.From(ctx)`.

## Laravel Go logs to stderr by default

Laravel Go writes logs to **stderr** unless told otherwise, so a fresh application has no log files and the page says so.
Turn on its **daily file channel** in `.env`:

```dotenv
LOG_CHANNEL=daily          # or stderr,daily to keep the console output too
LOG_DAILY_DAYS=14          # how many daily files Laravel Go keeps
LOG_DAILY_FORMAT=text      # text (default) or json, the viewer reads both
```

Laravel Go then writes `storage/logs/laravel-YYYY-MM-DD.log`, one file per day, which is what this package lists (newest
first). Both formats are understood: `time=... level=ERROR msg="..." key=value` lines and one JSON object per line. Log
files of a PHP Laravel application in `storage/logs` open too, so you can use the viewer next to a PHP application.

## Guard it

Logs contain tokens, e-mail addresses and stack traces. The package is therefore careful:

- The routes are **off** unless `APP_ENV` is `local` or `testing`. Switch them on elsewhere with
  `LOGVIEWER_ENABLED=true`.
- Enabled outside local and testing, `Register` **refuses to start** (`logviewer.ErrUnguarded`) unless you set
  `Config.Middleware`. `Config.AllowUnguarded = true` skips the check, only for a path that something else protects.
- `Config.Middleware` runs after the web stack (session, CSRF), so authentication middleware and
  `logviewer.Authorize(func(r *web.Request) bool)` (403 unless it returns true) work as usual.
- Clean and delete are **off** by default (`LOGVIEWER_ALLOW_CLEAN`, `LOGVIEWER_ALLOW_DELETE`). They are `POST` routes
  under CSRF protection, unlike the original package's `GET` links. Disabled actions have no route at all.
- File names are relative paths checked against the log directory (no `..`, no links out, only files matching the
  pattern); a bad name is a 404.

## Routes

| Route | Meaning |
| --- | --- |
| `GET /log-viewer?file=&level=&q=&page=` | HTML page; with `Accept: application/json` the same data as JSON (`files`, `current_file`, `logs`, `total`, `page`, `pages`, `counts`). Without `file` it shows the newest top-level file. |
| `GET /log-viewer/download?file=` | Download one file (`LOGVIEWER_ALLOW_DOWNLOAD`). |
| `POST /log-viewer/clean` (`file`) | Empty a file (`LOGVIEWER_ALLOW_CLEAN`). |
| `POST /log-viewer/delete` (`file`) | Delete a file (`LOGVIEWER_ALLOW_DELETE`). |
| `POST /log-viewer/delete-all` | Delete every log file (`LOGVIEWER_ALLOW_DELETE`). |

The routes are added with the web middleware stack, below `LOGVIEWER_PATH`.

## Configuration

Environment variables, each overridable in a configure function (`cfg.Dir = ...`).

| Variable | Default | Meaning |
| --- | --- | --- |
| `LOGVIEWER_ENABLED` | true for `local` and `testing`, else false | Register the routes. |
| `LOGVIEWER_PATH` | `/log-viewer` | URL path of the page. |
| `LOGVIEWER_STORAGE_PATH` | `storage/logs` of the application | Directory with the log files. |
| `LOGVIEWER_PATTERN` | `*.log` | File name pattern(s), comma-separated, case-insensitive. |
| `LOGVIEWER_MAX_FILE_SIZE` | `52428800` (50 MiB) | Larger files are not displayed, only downloaded. |
| `LOGVIEWER_PER_PAGE` | `50` | Entries per page (at most 1000). |
| `LOGVIEWER_ALLOW_DOWNLOAD` | `true` | Download action. |
| `LOGVIEWER_ALLOW_CLEAN` | `false` | Clean action. |
| `LOGVIEWER_ALLOW_DELETE` | `false` | Delete and delete-all actions. |
| `LOGVIEWER_TITLE` | `Log viewer` | Page title. |

Code-only settings: `Middleware`, `AllowUnguarded`, and `Render func(r *web.Request, page Page) *web.Response` to
replace the built-in page (the counterpart of publishing the original package's view). The built-in page has no
external assets, no CDN and no script (only an inline `confirm` on the destructive buttons), is light or dark by the
browser's setting, and escapes all log text.

## Coverage of rap2hpoutre/laravel-log-viewer

| Feature | Status |
| --- | --- |
| Route and page with files and parsed entries (level, date, context, text, stack) | done |
| `max_file_size`, `pattern`, `storage_path` settings (`LOGVIEWER_*`) | done |
| Download, clean, delete, delete all | done (POST with CSRF, destructive ones off by default) |
| JSON output (`wantsJson`) | done |
| Folders and subfolders in the list | done |
| Path traversal protection | done, stricter |
| Package registration (service provider, config) | done (`Register`, `From`) |
| Guard by middleware | done, and required outside local and testing |
| Publishable view | partly (`Config.Render` instead of a published Blade file) |
| Laravel Go daily file channel, text and JSON | done (extra) |
| Several storage directories as an array | not done |
| Encrypted file ids | not applicable (names validated) |
| DataTables client-side table | replaced by server-side search, level filter and paging |
| Console commands, events | none in the original |

Estimated coverage: about 85 percent of the PHP package including its Laravel integration.

## Tests

`go test ./...` runs against an application built with `laraveltest`, a temporary log directory and, for the daily
channel, a real Laravel Go application writing its own `laravel-DATE.log`. Nothing touches the network.

## License

MIT. See [LICENSE](LICENSE) and [NOTICE](NOTICE).
