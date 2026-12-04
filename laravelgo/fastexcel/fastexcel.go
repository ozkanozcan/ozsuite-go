// Package fastexcel is the Laravel Go adapter of the fastexcel core module
// (github.com/ozkanozcan/ozsuite-go/fastexcel): spreadsheet import and export
// (xlsx, csv, ods) configured from the environment, reachable from any
// context, with download and upload helpers for HTTP handlers.
//
// It is the Laravel Go counterpart of the PHP package rap2hpoutre/fast-excel.
// This package is a community package, not an official Laravel package.
//
// Install it in bootstrap/app.go:
//
//	Packages: []laravel.Package{fastexcel.New()},
//
// then export from a handler:
//
//	func Users(r *web.Request) *web.Response {
//		users, _ := model.Query[User]().Get(r)
//		return fastexcel.Download(fastexcel.From(r), "users.xlsx", fastexcel.NewSheet("", users))
//	}
package fastexcel

import (
	"context"
	"errors"
	"fmt"
	"iter"
	"strconv"
	"sync/atomic"

	core "github.com/ozkanozcan/ozsuite-go/fastexcel"
	laravel "go.laravel.com"
	"go.laravel.com/config"
)

// Types of the core module, re-exported so applications import one package.
type (
	// FastExcel imports and exports spreadsheets, see the core module.
	FastExcel = core.FastExcel
	// Row is one row, ordered, with optional column names.
	Row = core.Row
	// Sheet is a named source of rows for an export.
	Sheet = core.Sheet
	// SheetRows is the rows of one imported sheet.
	SheetRows = core.SheetRows
	// Source yields rows, and may fail.
	Source = core.Source
	// Cell is a value with its own style, or a formula.
	Cell = core.Cell
	// Style is the formatting of a cell or row (xlsx).
	Style = core.Style
	// Format is a file format: xlsx, csv or ods.
	Format = core.Format
	// CSVConfig is the csv dialect.
	CSVConfig = core.CSVConfig
	// ValueFormat forces how a column's values are written.
	ValueFormat = core.ValueFormat
	// RowConverter is implemented by values that turn themselves into a row.
	RowConverter = core.RowConverter
)

// Formats and value formats.
const (
	// FormatUnknown is the zero Format.
	FormatUnknown = core.FormatUnknown
	// FormatXLSX is an Excel workbook.
	FormatXLSX = core.FormatXLSX
	// FormatCSV is delimited text.
	FormatCSV = core.FormatCSV
	// FormatODS is an OpenDocument spreadsheet.
	FormatODS = core.FormatODS
	// AsString writes numbers as text cells.
	AsString = core.AsString
	// AsNumber turns numeric text into numbers.
	AsNumber = core.AsNumber
)

// Errors of the core module, for errors.Is.
var (
	// ErrUnsupportedData means a value cannot be turned into rows.
	ErrUnsupportedData = core.ErrUnsupportedData
	// ErrMultipleSheets means csv got more than one sheet.
	ErrMultipleSheets = core.ErrMultipleSheets
	// ErrUnknownFormat means the file type could not be determined.
	ErrUnknownFormat = core.ErrUnknownFormat
	// ErrInvalidColumn means a bad column reference.
	ErrInvalidColumn = core.ErrInvalidColumn
	// ErrInvalidOption means a setting is out of range.
	ErrInvalidOption = core.ErrInvalidOption
	// ErrSheetNotFound means the selected sheet does not exist.
	ErrSheetNotFound = core.ErrSheetNotFound
	// ErrNotSupported means the option cannot be used with the operation.
	ErrNotSupported = core.ErrNotSupported
)

// Constructors and helpers of the core module.
var (
	// NewExcel returns a FastExcel with the core module's defaults, ignoring
	// the FASTEXCEL_* settings. Use [From] to start from the configured defaults.
	NewExcel = core.New
	// NewRow builds a keyed row from alternating names and values.
	NewRow = core.NewRow
	// ListRow builds a positional row.
	ListRow = core.ListRow
	// NewSheet builds a sheet from a slice, rows or any accepted data.
	NewSheet = core.NewSheet
	// Rows turns data into a Source.
	Rows = core.Rows
	// ToRow converts one item to a row.
	ToRow = core.ToRow
	// Collect reads a Source into a slice.
	Collect = core.Collect
	// StyledCell returns a cell with a style.
	StyledCell = core.StyledCell
	// FormulaCell returns a live formula cell.
	FormulaCell = core.FormulaCell
	// FormatFromName picks the format from a file name.
	FormatFromName = core.FormatFromName
	// ColumnIndex resolves a column reference to its 1-based index.
	ColumnIndex = core.ColumnIndex
	// ColumnLetters converts a 1-based column index to letters.
	ColumnLetters = core.ColumnLetters
	// DefaultCSV is the default csv dialect.
	DefaultCSV = core.DefaultCSV
)

// FromSlice yields one row per item of the slice.
func FromSlice[T any](items []T) Source { return core.FromSlice(items) }

// FromSeq yields one row per item of the iterator.
func FromSeq[T any](seq iter.Seq[T]) Source { return core.FromSeq(seq) }

// FromSeq2 yields one row per item of an iterator that can fail, such as the
// Cursor and Lazy methods of the Laravel Go model builder.
func FromSeq2[T any](seq iter.Seq2[T, error]) Source { return core.FromSeq2(seq) }

// MapSlice builds rows with a callback that can skip items.
func MapSlice[T any](items []T, fn func(T) (Row, bool)) Source { return core.MapSlice(items, fn) }

// MapSeq builds rows from an iterator with a callback that can skip items.
func MapSeq[T any](seq iter.Seq[T], fn func(T) (Row, bool)) Source { return core.MapSeq(seq, fn) }

// MapSeq2 builds rows from a cursor with a callback that can skip items.
func MapSeq2[T any](seq iter.Seq2[T, error], fn func(T) (Row, bool)) Source {
	return core.MapSeq2(seq, fn)
}

// Config is the package's settings, read from the environment by Register.
// They are the defaults of every FastExcel that [From] returns.
type Config struct {
	// CSV is the csv dialect (FASTEXCEL_CSV_DELIMITER, FASTEXCEL_CSV_ENCLOSURE,
	// FASTEXCEL_CSV_ENCODING, FASTEXCEL_CSV_BOM).
	CSV CSVConfig
	// EscapeFormulas writes text starting with "=" as text instead of as a
	// formula (FASTEXCEL_ESCAPE_FORMULAS).
	EscapeFormulas bool
	// AutoSize sizes xlsx columns to their content (FASTEXCEL_AUTOSIZE).
	AutoSize bool
	// AutoSizeMax is the widest an auto sized column gets, in characters
	// (FASTEXCEL_AUTOSIZE_MAX).
	AutoSizeMax float64
	// HidePrefix leaves out columns whose name starts with it
	// (FASTEXCEL_HIDE_PREFIX). Empty means no column is hidden.
	HidePrefix string
}

// DefaultConfig returns the settings used when the environment sets nothing:
// comma, double quote, UTF-8 with a BOM, formulas live, no auto size, no hidden columns.
func DefaultConfig() Config {
	return Config{CSV: core.DefaultCSV(), AutoSizeMax: 60}
}

// New returns a FastExcel with these settings, or the first error in them.
func (c Config) New() (*FastExcel, error) {
	x := core.New().SetCSV(c.CSV).EscapeFormulas(c.EscapeFormulas)
	if c.AutoSize {
		x.AutoSizeColumns(true, c.AutoSizeMax, 0)
	}
	if c.HidePrefix != "" {
		x.HideColumnsPrefixedWith(c.HidePrefix)
	}

	return x, x.Err()
}

// Package installs spreadsheet import and export in a Laravel Go application.
// Create it with [New].
type Package struct {
	configure []func(*Config)
	template  atomic.Pointer[FastExcel]
}

// New returns the package. Each configure function changes the settings that
// Register read from the environment, before the defaults are built.
func New(configure ...func(*Config)) *Package {
	return &Package{configure: configure}
}

// Register reads the FASTEXCEL_* settings, applies the configure functions,
// builds the default FastExcel and registers the package service. It returns
// an error, which stops the application from starting, when a setting is
// invalid. It is safe to call more than once.
func (p *Package) Register(app *laravel.Registrar) error {
	cfg := configFromEnv(app.Env())
	for _, change := range p.configure {
		change(&cfg)
	}
	x, err := cfg.New()
	if err != nil {
		return fmt.Errorf("%w (check the FASTEXCEL_* settings in your .env file)", err)
	}
	p.template.Store(x)

	app.Services(p)

	return nil
}

// Excel returns a new FastExcel with the configured defaults. Each call gives
// an independent instance, so options set on it never leak to other callers.
// Before Register it has the core module's defaults.
func (p *Package) Excel() *FastExcel {
	if t := p.template.Load(); t != nil {
		return t.Clone()
	}

	return core.New()
}

// From returns a new FastExcel with the configured defaults for the
// application that ctx carries. Like laravel.ServicesOf it panics when the
// application did not install the package.
func From(ctx context.Context) *FastExcel {
	return laravel.ServicesOf[*Package](ctx).Excel()
}

func configFromEnv(env *config.Env) Config {
	def := DefaultConfig()

	return Config{
		CSV: CSVConfig{
			Delimiter: env.Value("FASTEXCEL_CSV_DELIMITER", def.CSV.Delimiter, runeParser("isn't a single character, or tab")),
			Enclosure: env.Value("FASTEXCEL_CSV_ENCLOSURE", def.CSV.Enclosure, runeParser("isn't a single character")),
			Encoding:  env.String("FASTEXCEL_CSV_ENCODING", def.CSV.Encoding),
			BOM:       env.Bool("FASTEXCEL_CSV_BOM", def.CSV.BOM),
		},
		EscapeFormulas: env.Bool("FASTEXCEL_ESCAPE_FORMULAS", def.EscapeFormulas),
		AutoSize:       env.Bool("FASTEXCEL_AUTOSIZE", def.AutoSize),
		AutoSizeMax:    env.Value("FASTEXCEL_AUTOSIZE_MAX", def.AutoSizeMax, floatParser),
		HidePrefix:     env.String("FASTEXCEL_HIDE_PREFIX", def.HidePrefix),
	}
}

// runeParser parses one character; "tab" and a literal \t mean a tab. The
// error text finishes the sentence `NAME is set to "value", which ...`.
func runeParser(problem string) func(string) (rune, error) {
	return func(value string) (rune, error) {
		switch value {
		case "tab", `\t`:
			return '\t', nil
		}
		runes := []rune(value)
		if len(runes) != 1 {
			return 0, errors.New(problem)
		}

		return runes[0], nil
	}
}

func floatParser(value string) (float64, error) {
	f, err := strconv.ParseFloat(value, 64)
	if err != nil {
		return 0, errors.New("isn't a number")
	}

	return f, nil
}
