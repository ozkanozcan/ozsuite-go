# fastexcel

Import and export spreadsheets (xlsx, csv, ods) from Go with a small fluent API, streaming rows so large files do not
fill memory. Part of OzSuite for Go. Laravel Go counterpart of
[`rap2hpoutre/fast-excel`](https://github.com/rap2hpoutre/fast-excel) by Raphaël Huchet (rap2h), which is built on
OpenSpout. A community package, not an official Laravel package.

This is the framework-free core module. For Laravel Go (settings from `.env`, `From(ctx)`, download and upload helpers)
use the adapter [laravelgo/fastexcel](../laravelgo/fastexcel).

xlsx is read and written with [`github.com/xuri/excelize/v2`](https://github.com/xuri/excelize) (BSD 3-Clause). csv uses
a small parser and writer in this module (any delimiter, enclosure and charset), ods uses `archive/zip` and
`encoding/xml` from the standard library.

**Laravel Go compatibility:** the adapter module [laravelgo/fastexcel](../laravelgo/fastexcel) requires Laravel Go v0.3.0
since v0.1.1.

## Install

```shell
go get github.com/ozkanozcan/ozsuite-go/fastexcel
```

Requires Go 1.26 or newer (excelize's requirement).

## Export

```go
x := fastexcel.New()

// A slice of structs, maps, Rows or [][]any. The header row comes from the field names.
path, err := x.ExportFile("users.xlsx", fastexcel.NewSheet("", users))

// Several sheets, named
_, err = x.ExportFile("report.xlsx",
	fastexcel.NewSheet("Users", users),
	fastexcel.NewSheet("Orders", orders))

// To any writer, in any format
err = x.Export(w, fastexcel.FormatCSV, fastexcel.NewSheet("", users))
```

`ExportFile` picks the format from the name like the PHP package: a name ending in `csv` or `ods` is that format,
everything else is xlsx. csv takes one sheet only (`ErrMultipleSheets` otherwise).

Struct fields become columns named by the `excel` tag, else the `json` tag, else the field name (`excel:"-"` skips a
field, embedded structs are flattened). A type can control its row by implementing `ExcelRow() fastexcel.Row`. A `Row`
is ordered: `fastexcel.NewRow("Name", "Ada", "Age", 36)`.

### Streaming and generators

Rows are read from the source and written one at a time. A source is any `iter.Seq2[Row, error]`:

```go
// a database cursor (Laravel Go's model builder returns iter.Seq2[T, error])
src := fastexcel.FromSeq2(model.Query[User]().Cursor(ctx))

// a generator with a callback that maps and skips items, like PHP's export($path, fn)
src = fastexcel.MapSeq(users, func(u User) (fastexcel.Row, bool) {
	if !u.Active {
		return fastexcel.Row{}, false
	}
	return fastexcel.NewRow("Name", u.Name, "Email", u.Email), true
})
_, err := x.ExportFile("active.xlsx", fastexcel.Sheet{Rows: src})
```

An error from the source stops the export and is returned; `ExportFile` then removes the partial file.

### Options

```go
x := fastexcel.New().
	WithoutHeaders().                             // no header row
	LimitRows(1000).                              // at most 1000 data rows
	HideColumnsPrefixedWith("_").                 // helper columns that stay out of the file
	StringValues(true).                           // numbers as text, keeps leading zeros
	ColumnFormat(map[string]fastexcel.ValueFormat{"price": fastexcel.AsNumber}).
	EscapeFormulas(true).                         // "=..." stays text
	HeaderStyle(fastexcel.Style{Bold: true, BackgroundColor: "#DDDDDD"}).
	RowsStyle(fastexcel.Style{FontName: "Arial"}).
	ColumnStyles(fastexcel.Style{NumberFormat: "0.00"}).
	AutoSizeColumns(true, 60, 0).                 // buffers one sheet in memory
	RightToLeft(true).
	Transpose()
```

A value in a row can be a `fastexcel.StyledCell(value, style)` or a `fastexcel.FormulaCell("SUM(A2:A9)")`. Text that
starts with `=` becomes a live formula unless `EscapeFormulas(true)`. `time.Time` values get a date format
automatically. csv settings: `ConfigureCSV(delimiter, enclosure rune, encoding string, bom bool)`, where the encoding is
any IANA name (`windows-1254`, `ISO-8859-9`, ...) and the BOM applies to UTF-8.

## Import

```go
rows, err := fastexcel.New().ImportFile("users.xlsx")
for _, row := range rows {
	fmt.Println(row.String("Name"), row.Keys)
}

// Streaming: one row at a time, the file is closed when the loop ends
for row, err := range fastexcel.New().LimitRows(100).ImportSeqFile("big.xlsx") {
	if err != nil { return err }
	// ...
}

// Every sheet, with its name
sheets, err := fastexcel.New().ImportSheetsFile("report.xlsx")

// From a reader (xlsx and ods are read into memory first)
rows, err = fastexcel.New().Import(r, fastexcel.FormatXLSX)
```

Rows carry the header row as `Keys` (shared between rows, do not modify it). Cell values are text: dates and numbers
come as the file shows them (xlsx) or stores them (csv, ods); `Row.Int`, `Row.Float` and `Row.Bool` convert. An empty
header becomes `column_N`, a repeated one gets a suffix (`Name`, `Name_2`). Fully empty rows are skipped, but they still
count for row numbers.

| Option | Meaning |
| --- | --- |
| `Sheet(n)` / `SheetName(name)` | Sheet to read (`ErrSheetNotFound` when missing). |
| `WithoutHeaders()` | Positional rows; `Row.Map()` names them `A`, `B`, ... |
| `StartRow(n)` | First row to read (1-based). The header is read from it unless `HeaderRow` is set. |
| `HeaderRow(n)` | Read the header from row n while data starts at `StartRow`, for chunked imports. |
| `LimitRows(n)` | Stop after n data rows. |
| `LimitColumns(8 or "H")` | Stop each row after that column. |
| `OnlyColumns("A", 3, "AA")` | Keep only these columns, in this order. |
| `Transpose()` | Every column becomes a row whose first cell is the column name (not with `ImportSeq`). |

A file without a known suffix is sniffed: a zip with an OpenDocument mimetype is ods, any other zip xlsx, anything else
csv. Invalid options (for example `LimitColumns("1A")`) are remembered and returned by the next import or export; see
`Err()`.

## Coverage

What of `rap2hpoutre/fast-excel` this module covers (core only; Laravel integration is in the adapter).

| PHP feature | Status |
| --- | --- |
| `import`, `importSheets`, `importLazy` | Done (`ImportFile`, `ImportSheetsFile`, `ImportSeqFile`, and reader variants) |
| `export` to xlsx, csv, ods | Done |
| `download` | In the adapter (`Download`) |
| Collections, arrays, generators, queries as export data | Done (slices, iterators, cursors via `FromSeq2`); Eloquent models are replaced by structs and `RowConverter` |
| Export callback (map, skip) | Done (`MapSlice`, `MapSeq`, `MapSeq2`) |
| `SheetCollection`, sheet names | Done (`NewSheet(name, data)`) |
| `sheet()`, `startRow`, `headerRow`, `limitRows`, `limitColumns`, `onlyColumns`, `withoutHeaders` | Done |
| `withSheetsNames`, `withSheetContext` | Done by design: `ImportSheets` results always carry the sheet name |
| `transpose` | Done, with a different export shape (column name first instead of an index header) |
| `configureCsv` (delimiter, enclosure, encoding, BOM) | Done, also applied when writing |
| Header, rows, per column and per cell styles | Done for xlsx; ods and csv ignore styles |
| `stringValues`, `setColumnFormat`, `escapeFormulas`, `hideColumnsPrefixedWith` | Done |
| `autoSizeColumns` | Done for xlsx (heuristic, buffers one sheet) |
| `rightToLeft` | Done for xlsx |
| Formulas as cells | Done (`FormulaCell`, live formulas from `=` text) |
| Typed values on import (numbers, dates as typed values) | Not done: values are text, use `Row.Int` and friends |
| `configureReaderUsing` (deprecated), `configureWriterUsing`, `configureOptionsUsing` | Not applicable: they expose OpenSpout objects |
| Styles, widths and right to left in ods | Not done |
| Reading xlsx from `php://` streams and PHP `UploadedFile` | Replaced by `io.Reader` and the adapter's upload helpers |

Core estimate: about 88% of the PHP package's features, about 92% together with the adapter.

## Differences from the PHP package

- Rows are ordered `Row` values, not PHP arrays; import returns text values.
- A missing sheet is an error instead of an empty result.
- The export callback is a function that builds the source (`MapSeq`), not a parameter of `export`.
- `autoSizeColumns` buffers one sheet, because excelize needs column widths before the first row.
- Option errors are returned by the next import or export instead of being thrown while chaining.

## Support and custom work

This package is built and maintained by [Özkan Özcan](https://ozkanozcan.com). See it running in the
[live demo](https://godemo.ozkanozcan.com).

Need a fix sooner, a custom feature, a port of another Laravel package, or a project moved to Laravel Go?
[Hire me](https://ozkanozcan.com/laravel-rust/?utm_source=github&utm_medium=readme&utm_campaign=ozsuite-go-fastexcel): I reply within one working day.

## License

MIT. See [NOTICE](NOTICE) for the original package's copyright and the libraries used.
