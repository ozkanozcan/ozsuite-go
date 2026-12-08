# laravelgo/fastexcel

Spreadsheet import and export (xlsx, csv, ods) for [Laravel Go](https://laravel.com/go): settings from `.env`, a service
reachable from any context, streamed downloads and upload imports for HTTP handlers. A thin adapter over the
framework-independent [fastexcel](../../fastexcel) core module. Part of OzSuite for Go.

Laravel Go counterpart of [`rap2hpoutre/fast-excel`](https://github.com/rap2hpoutre/fast-excel) by Raphaël Huchet
(rap2h). xlsx is handled by [`excelize`](https://github.com/xuri/excelize) (BSD 3-Clause), csv and ods by this project.

A community package, not an official Laravel package. Laravel Go is pre-1.0, so its API may change; all framework code
lives in this module, the core does not depend on it.

## Install

```shell
go get github.com/ozkanozcan/ozsuite-go/laravelgo/fastexcel
```

Requires Go 1.27 and Laravel Go v0.1.0 or newer; tested with v0.3.0. List the package in `bootstrap/app.go`:

```go
import (
	laravel "go.laravel.com"

	"github.com/ozkanozcan/ozsuite-go/laravelgo/fastexcel"
)

func Options() laravel.Options {
	return laravel.Options{
		Packages: []laravel.Package{fastexcel.New()},
	}
}
```

`fastexcel.New` accepts functions that change the settings after they are read from the environment:

```go
fastexcel.New(func(cfg *fastexcel.Config) { cfg.CSV.Delimiter = ';'; cfg.EscapeFormulas = true })
```

## Configuration

Every setting is optional (see [.env.example](.env.example)). `Register` returns an error, so the application refuses to
start, when a value is invalid.

| Variable | Default | Meaning |
| --- | --- | --- |
| `FASTEXCEL_CSV_DELIMITER` | `,` | csv delimiter, one character or `tab`. |
| `FASTEXCEL_CSV_ENCLOSURE` | `"` | csv quote character. |
| `FASTEXCEL_CSV_ENCODING` | `UTF-8` | csv charset, any IANA name (`ISO-8859-9`, `windows-1254`). |
| `FASTEXCEL_CSV_BOM` | `true` | Write a UTF-8 BOM in csv files. |
| `FASTEXCEL_ESCAPE_FORMULAS` | `false` | Write text starting with `=` as text, not a formula. |
| `FASTEXCEL_AUTOSIZE` | `false` | Size xlsx columns to their content. |
| `FASTEXCEL_AUTOSIZE_MAX` | `60` | Widest auto sized column, up to 255. |
| `FASTEXCEL_HIDE_PREFIX` | empty | Leave out columns whose name starts with this. |

## Export from a handler

`fastexcel.From(ctx)` returns a new `*FastExcel` with the configured defaults (every call is independent, so options you
set never leak to other requests). `Download` streams it as an attachment; the format comes from the file name.

```go
func Users(r *web.Request) *web.Response {
	users, err := model.Query[User]().Get(r)
	if err != nil {
		return web.Fail(err)
	}

	return fastexcel.Download(fastexcel.From(r).HeaderStyle(fastexcel.Style{Bold: true}),
		"users.xlsx", fastexcel.NewSheet("Users", users))
}

// A large table: stream a database cursor row by row into a csv download.
func AllUsers(r *web.Request) *web.Response {
	return fastexcel.Download(fastexcel.From(r), "all-users.csv",
		fastexcel.Sheet{Rows: fastexcel.FromSeq2(model.Query[User]().Cursor(r))})
}
```

Invalid options, or several sheets for csv, produce the `web.Fail` response before any byte is sent. xlsx and ods are
assembled as they are written to the response. See the [core README](../../fastexcel/README.md) for structs and tags,
callbacks (`MapSeq2`), styles, formats and every option.

## Import an upload

```go
type ImportForm struct {
	File *web.Upload `json:"file"`
}

func Import(r *web.Request) *web.Response {
	form, err := r.Bind[ImportForm]()
	if err != nil {
		return web.Fail(err)
	}
	rows, err := fastexcel.ImportUpload(fastexcel.From(r).LimitRows(5000), form.File)
	if err != nil {
		return web.Fail(err)
	}
	for _, row := range rows {
		_ = row.String("Email")
	}
	// ...
}
```

Uploads are stored under a temporary name, so the format comes from the client's file name and falls back to sniffing the
content. `ImportUploadSheets` reads every sheet. Validate size and type of the upload first. For a stored file or a
reader use `ImportFile` and `Import` on the `*FastExcel`.

## Coverage

| PHP feature | Status |
| --- | --- |
| Everything in the [core coverage table](../../fastexcel/README.md#coverage) | See there (about 88%) |
| `download()` streamed response | Done (`Download`) |
| Import of an uploaded file | Done (`ImportUpload`, `ImportUploadSheets`) |
| Service provider, `fastexcel()` helper, facade | Done as `Package`, `From(ctx)` |
| Config | `.env` settings and `fastexcel.New(func(*Config))` |
| Artisan commands, events, migrations | Not applicable: the PHP package has none |
| Eloquent models and queries as data | Replaced by model cursors through `FromSeq2` and structs |

About 92% of the PHP package, including its Laravel integration.

## Testing

The tests boot the real package with `laraveltest.New`, download files from routes and upload files with
`client.Upload`. No network is used.

```go
client := laraveltest.New(t,
	laravel.Options{Packages: []laravel.Package{fastexcel.New()}},
	laraveltest.Env(map[string]string{"FASTEXCEL_CSV_DELIMITER": "tab"}),
)
x := fastexcel.From(client.Context())
```

## License

MIT. See [NOTICE](NOTICE) for the original package's copyright and the libraries used.
