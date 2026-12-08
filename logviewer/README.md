# logviewer

Read, parse, filter and manage application log files, and render them as an HTML page. Standard library only, no
framework needed. Part of OzSuite for Go. It is the Go counterpart of the PHP package
[`rap2hpoutre/laravel-log-viewer`](https://github.com/rap2hpoutre/laravel-log-viewer) (credit to rap2hpoutre and its
contributors).

For Laravel Go use the adapter module, see [laravelgo/logviewer](../laravelgo/logviewer).
A community package, not an official Laravel package.

**Laravel Go compatibility:** the adapter module [laravelgo/logviewer](../laravelgo/logviewer) requires Laravel Go v0.3.0
since v0.1.1.

## Install

```shell
go get github.com/ozkanozcan/ozsuite-go/logviewer
```

Requires Go 1.24 or newer.

## Usage

```go
v, err := logviewer.New(logviewer.Config{Dir: "storage/logs"}) // Pattern "*.log", MaxFileSize 50 MiB by default
if err != nil {
	return err // wraps logviewer.ErrInvalidConfig
}

files, _ := v.Files()           // recursive, newest name first: laravel-2026-12-03.log, laravel-2026-12-02.log, ...
log, err := v.Read(files[0].Path) // entries newest first; ErrFileTooLarge (with log.File set) over the size limit
page := logviewer.Select(log.Entries, logviewer.Query{Level: "error", Search: "timeout", Page: 1, PerPage: 50})

for _, e := range page.Entries {
	fmt.Println(e.Date, e.Level, e.Env, e.Message, e.Stack)
}

path, _ := v.Resolve("worker/jobs.log") // checked absolute path, for a download
_ = v.Clean("laravel-2026-12-02.log")   // empty the file
_ = v.Delete("laravel-2026-12-01.log")  // remove one file
n, _ := v.DeleteAll("")                 // remove every log file, or only those of a subfolder
```

### Formats

`ParseEntries` reads three kinds of line, mixed freely in one file:

| Format | Example | Source |
| --- | --- | --- |
| Laravel | `[2026-12-03 10:00:00] local.ERROR: message {"exception":...}` | PHP Laravel (Monolog), also `[2026-12-03T10:00:00.123+00:00]` |
| slog text | `time=2026-12-03T10:00:00.000+01:00 level=ERROR msg="message" key=value` | Laravel Go daily channel (default text format), any `log/slog` text handler |
| JSON | `{"time":"...","level":"error","message":"...","context":{...}}` | Laravel Go JSON channel, Monolog JSON formatter (`level_name`, `datetime`, `channel`) |

Levels: debug, info, notice, warning, error, critical, alert, emergency, processed, failed (`WARN` and `ERROR+4` from
slog are mapped). A line that is not a header (a stack trace, a wrapped message) belongs to the entry above as `Stack`.
Lines before the first header are dropped. A file with no header at all becomes one level-less entry per line, like the
original package does (`Log.Plain` is true).

### Safety

Names given to `Read`, `Resolve`, `Clean` and `Delete` are paths relative to `Dir`, validated before any disk access:
empty, absolute, `..` and backslash names give `ErrInvalidPath`. The path is then resolved through links and must
stay inside `Dir`, be a regular file and match the pattern (`ErrNotFound` otherwise). Links are not listed. The
original package passes encrypted file names around; this module validates names strictly instead, so no key is needed.

### HTML page

`RenderPage(w, Page{...})` writes a self-contained page (no CDN, no JavaScript framework; light and dark by
`prefers-color-scheme`): file list by folder, level badges, search, level filter with counts, collapsible stack traces,
paging and the download, clean and delete buttons that `Page.AllowDownload`, `AllowClean` and `AllowDelete` switch on.
It is the original page with server-side search and paging in place of DataTables. All text is HTML-escaped.

## Coverage of rap2hpoutre/laravel-log-viewer

| Feature | Status |
| --- | --- |
| Parse entries: date, environment, level, message, `in file:line`, stack | done |
| Level to severity class and icon, all ten levels | done |
| Plain fallback for files without Laravel headers | done |
| List files recursively, newest first, by pattern (`LOGVIEWER_PATTERN`) | done (several patterns, case-insensitive) |
| Folders, tree of folders and files (`getFolders`, `foldersAndFiles`) | done |
| Size limit (`max_file_size`) | done (the file can still be downloaded) |
| Download, clean (truncate), delete, delete all | done (core functions) |
| Path traversal protection | done, stricter (links resolved, pattern enforced) |
| Several storage directories (`storage_path` as an array) | not done (one `Dir`) |
| Encrypted file ids in URLs | not applicable (names are validated instead) |
| DataTables sorting and client-side search | replaced by server-side search, level filter, paging |
| Lumen and Laravel 4 support | not applicable |
| Extra: slog text and JSON lines, Laravel Go daily files | done |

Estimated coverage of the PHP package's features: about 85 percent (the rest is the multi-directory option and the
client-side table).

## Support and custom work

This package is built and maintained by [Özkan Özcan](https://ozkanozcan.com). See it running in the
[live demo](https://godemo.ozkanozcan.com).

Need a fix sooner, a custom feature, a port of another Laravel package, or a project moved to Laravel Go?
[Hire me](https://ozkanozcan.com/laravel-rust/?utm_source=github&utm_medium=readme&utm_campaign=ozsuite-go-logviewer): I reply within one working day.

## License

MIT. See [LICENSE](LICENSE) and [NOTICE](NOTICE).
