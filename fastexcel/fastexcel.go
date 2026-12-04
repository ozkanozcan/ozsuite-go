package fastexcel

import (
	"fmt"
	"path/filepath"
	"strings"
)

// Format is a spreadsheet file format.
type Format int

const (
	// FormatUnknown is the zero value: the format could not be determined.
	FormatUnknown Format = iota
	// FormatXLSX is an Excel workbook (Office Open XML).
	FormatXLSX
	// FormatCSV is delimited text.
	FormatCSV
	// FormatODS is an OpenDocument spreadsheet.
	FormatODS
)

// String returns the extension without the dot, or "unknown".
func (f Format) String() string {
	switch f {
	case FormatXLSX:
		return "xlsx"
	case FormatCSV:
		return "csv"
	case FormatODS:
		return "ods"
	}

	return "unknown"
}

// ContentType returns the media type of the format.
func (f Format) ContentType() string {
	switch f {
	case FormatXLSX:
		return "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
	case FormatCSV:
		return "text/csv; charset=utf-8"
	case FormatODS:
		return "application/vnd.oasis.opendocument.spreadsheet"
	}

	return "application/octet-stream"
}

// FormatFromName picks the format from a file name the way the PHP package
// does: a name ending in csv or ods (any case) is that format, a name ending
// in xlsx is xlsx. Any other name is FormatUnknown.
func FormatFromName(name string) Format {
	lower := strings.ToLower(name)
	switch {
	case strings.HasSuffix(lower, "csv"):
		return FormatCSV
	case strings.HasSuffix(lower, "ods"):
		return FormatODS
	case strings.HasSuffix(lower, "xlsx"):
		return FormatXLSX
	}

	return FormatUnknown
}

// exportFormat is the format an export to this name gets: csv and ods by
// suffix, everything else xlsx, as in the PHP package.
func exportFormat(name string) Format {
	if f := FormatFromName(name); f != FormatUnknown {
		return f
	}

	return FormatXLSX
}

// ValueFormat forces how a column's values are written, see [FastExcel.ColumnFormat].
type ValueFormat string

const (
	// AsString writes numbers as text cells, keeping leading zeros of IDs.
	AsString ValueFormat = "string"
	// AsNumber turns numeric text back into numbers.
	AsNumber ValueFormat = "number"
)

// CSVConfig is the csv dialect used for reading and writing.
type CSVConfig struct {
	// Delimiter separates fields. Default ','.
	Delimiter rune
	// Enclosure quotes fields. Default '"'.
	Enclosure rune
	// Encoding is an IANA charset name such as "UTF-8", "ISO-8859-9" or
	// "windows-1254". Default "UTF-8". It applies when reading and writing.
	Encoding string
	// BOM writes a UTF-8 byte order mark (only for UTF-8). Default true.
	BOM bool
}

// DefaultCSV is the default csv dialect: comma, double quote, UTF-8 with a BOM.
func DefaultCSV() CSVConfig {
	return CSVConfig{Delimiter: ',', Enclosure: '"', Encoding: "UTF-8", BOM: true}
}

// FastExcel imports and exports spreadsheets. Create one with [New]; its
// option methods change it and return it so they chain. An invalid option is
// remembered and returned by the next Import or Export call. A FastExcel is
// not safe for concurrent use, but it can run many imports and exports one
// after the other.
type FastExcel struct {
	err error

	// shared
	csv CSVConfig

	// import
	sheetIndex  int
	sheetName   string
	withHeader  bool
	startRow    int
	headerRow   int // 0 means "same as startRow"
	limitRows   int // 0 means no limit
	endColumn   int // 0 means no limit
	onlyColumns []int
	transpose   bool

	// export
	headerStyle        *Style
	rowsStyle          *Style
	headerColumnStyles []Style
	columnStyles       []Style
	stringValues       bool
	escapeFormulas     bool
	columnFormats      map[string]ValueFormat
	hidePrefix         string
	hideColumns        bool
	rightToLeft        bool
	autoSize           bool
	autoSizeMax        float64
	autoSizeMin        float64
}

// New returns a FastExcel with the defaults: headers on, first sheet, start
// at row 1, no limits, csv with comma, double quote and a UTF-8 BOM.
func New() *FastExcel {
	return &FastExcel{
		csv:         DefaultCSV(),
		sheetIndex:  1,
		withHeader:  true,
		startRow:    1,
		autoSizeMax: 60,
	}
}

// Clone returns an independent copy, for sharing one configured instance as a
// template.
func (f *FastExcel) Clone() *FastExcel {
	c := *f
	c.onlyColumns = append([]int(nil), f.onlyColumns...)
	c.headerColumnStyles = append([]Style(nil), f.headerColumnStyles...)
	c.columnStyles = append([]Style(nil), f.columnStyles...)
	if f.columnFormats != nil {
		c.columnFormats = make(map[string]ValueFormat, len(f.columnFormats))
		for k, v := range f.columnFormats {
			c.columnFormats[k] = v
		}
	}

	return &c
}

func (f *FastExcel) fail(err error) *FastExcel {
	if f.err == nil {
		f.err = err
	}

	return f
}

// Err returns the first invalid option, or nil.
func (f *FastExcel) Err() error { return f.err }

// Sheet selects the sheet to import by its 1-based position (default 1).
func (f *FastExcel) Sheet(position int) *FastExcel {
	if position < 1 {
		return f.fail(fmt.Errorf("%w: sheet position must be 1 or more", ErrInvalidOption))
	}
	f.sheetIndex, f.sheetName = position, ""

	return f
}

// SheetName selects the sheet to import by its name.
func (f *FastExcel) SheetName(name string) *FastExcel {
	f.sheetName = name

	return f
}

// WithoutHeaders treats every row as data. On import rows are positional, on
// export no header row is written.
func (f *FastExcel) WithoutHeaders() *FastExcel {
	f.withHeader = false

	return f
}

// StartRow is the 1-based row where reading starts (default 1). Without
// [FastExcel.HeaderRow] the headers are read from this row as well.
func (f *FastExcel) StartRow(row int) *FastExcel {
	if row < 1 {
		return f.fail(fmt.Errorf("%w: start row must be 1 or more", ErrInvalidOption))
	}
	f.startRow = row

	return f
}

// HeaderRow reads the headers from a specific row instead of from StartRow, so
// the data can start further down the file, which makes chunked imports
// possible:
//
//	x.HeaderRow(1).StartRow(155).LimitRows(100)
//
// 0 goes back to taking the headers from StartRow.
func (f *FastExcel) HeaderRow(row int) *FastExcel {
	if row < 0 {
		return f.fail(fmt.Errorf("%w: header row must be 0 or more", ErrInvalidOption))
	}
	f.headerRow = row

	return f
}

// LimitRows limits the number of data rows imported or exported. 0 removes the limit.
func (f *FastExcel) LimitRows(n int) *FastExcel {
	if n < 0 {
		return f.fail(fmt.Errorf("%w: row limit must be 0 or more", ErrInvalidOption))
	}
	f.limitRows = n

	return f
}

// LimitColumns stops reading each row after the given column, as a count (8)
// or a reference ("H"). nil removes the limit. Setting a limit clears an
// OnlyColumns list.
func (f *FastExcel) LimitColumns(column any) *FastExcel {
	if column == nil {
		f.endColumn = 0

		return f
	}
	n, err := ColumnIndex(column)
	if err != nil {
		return f.fail(err)
	}
	f.onlyColumns, f.endColumn = nil, n

	return f
}

// OnlyColumns keeps only the given columns when importing, as letters or
// 1-based indexes, in the order given. Setting a list clears a LimitColumns
// cap. Calling it with no columns removes the list.
func (f *FastExcel) OnlyColumns(columns ...any) *FastExcel {
	if len(columns) == 0 {
		f.onlyColumns = nil

		return f
	}
	seen := map[int]bool{}
	idx := make([]int, 0, len(columns))
	for _, c := range columns {
		n, err := ColumnIndex(c)
		if err != nil {
			return f.fail(err)
		}
		if seen[n] {
			return f.fail(fmt.Errorf("%w: OnlyColumns does not allow duplicate columns", ErrInvalidColumn))
		}
		seen[n] = true
		idx = append(idx, n)
	}
	f.endColumn, f.onlyColumns = 0, idx

	return f
}

// Transpose swaps rows and columns. On import every column becomes a row
// whose first cell is the column name; on export the same shape is written, so
// every source column becomes a row (with its name first when headers are on)
// and no header row is written. It cannot be combined with [FastExcel.ImportSeq].
func (f *FastExcel) Transpose() *FastExcel {
	f.transpose = true

	return f
}

// ConfigureCSV sets the csv dialect, like the PHP configureCsv. A zero
// delimiter or enclosure keeps the default, an empty encoding means UTF-8.
func (f *FastExcel) ConfigureCSV(delimiter, enclosure rune, encoding string, bom bool) *FastExcel {
	c := CSVConfig{Delimiter: delimiter, Enclosure: enclosure, Encoding: encoding, BOM: bom}

	return f.SetCSV(c)
}

// SetCSV sets the csv dialect from a [CSVConfig]; zero fields get defaults
// except BOM.
func (f *FastExcel) SetCSV(c CSVConfig) *FastExcel {
	d := DefaultCSV()
	if c.Delimiter == 0 {
		c.Delimiter = d.Delimiter
	}
	if c.Enclosure == 0 {
		c.Enclosure = d.Enclosure
	}
	if c.Encoding == "" {
		c.Encoding = d.Encoding
	}
	if c.Delimiter == c.Enclosure || c.Delimiter == '\n' || c.Delimiter == '\r' || c.Enclosure == '\n' || c.Enclosure == '\r' {
		return f.fail(fmt.Errorf("%w: csv delimiter and enclosure must differ and not be line breaks", ErrInvalidOption))
	}
	if _, err := csvEncoding(c.Encoding); err != nil {
		return f.fail(err)
	}
	f.csv = c

	return f
}

// HeaderStyle styles the header row (xlsx).
func (f *FastExcel) HeaderStyle(s Style) *FastExcel {
	f.headerStyle = &s

	return f
}

// RowsStyle styles every data row (xlsx). Column and cell styles are merged over it.
func (f *FastExcel) RowsStyle(s Style) *FastExcel {
	f.rowsStyle = &s

	return f
}

// HeaderColumnStyles styles the header cells by column position (0-based).
func (f *FastExcel) HeaderColumnStyles(styles ...Style) *FastExcel {
	f.headerColumnStyles = styles

	return f
}

// ColumnStyles styles the data cells by column position (0-based). A zero
// Style leaves that column alone.
func (f *FastExcel) ColumnStyles(styles ...Style) *FastExcel {
	f.columnStyles = styles

	return f
}

// StringValues writes every number as a text cell, keeping leading zeros and
// long numeric IDs such as phone numbers. [FastExcel.ColumnFormat] wins over it.
func (f *FastExcel) StringValues(enabled bool) *FastExcel {
	f.stringValues = enabled

	return f
}

// EscapeFormulas writes text starting with "=" as text. Without it, such text
// becomes a live formula in xlsx, as in the PHP package. Turn it on when
// exporting user-supplied text, which protects against formula injection.
func (f *FastExcel) EscapeFormulas(enabled bool) *FastExcel {
	f.escapeFormulas = enabled

	return f
}

// ColumnFormat forces the cell type of named columns, e.g.
// {"phone": AsString, "price": AsNumber}. These rules win over StringValues.
func (f *FastExcel) ColumnFormat(formats map[string]ValueFormat) *FastExcel {
	f.columnFormats = formats

	return f
}

// HideColumnsPrefixedWith leaves columns whose name starts with prefix (default
// "_" when empty) out of the file, header and rows. It is meant for helper
// values you need while building rows but do not want in the output. Only
// keyed rows are affected.
func (f *FastExcel) HideColumnsPrefixedWith(prefix string) *FastExcel {
	if prefix == "" {
		prefix = "_"
	}
	f.hidePrefix, f.hideColumns = prefix, true

	return f
}

// AutoSizeColumns sizes each xlsx column to fit its widest value, within
// [minWidth, maxWidth] characters (maxWidth at most 255). It is a heuristic
// (character count, adjusted for bold and font size), not Excel's AutoFit.
// Unlike plain export it buffers one sheet's rows in memory, because column
// widths must be written before the rows. Pass maxWidth 0 for the default 60.
func (f *FastExcel) AutoSizeColumns(enabled bool, maxWidth, minWidth float64) *FastExcel {
	if maxWidth == 0 {
		maxWidth = 60
	}
	if maxWidth < 0 || maxWidth > 255 {
		return f.fail(fmt.Errorf("%w: auto size max width must be between 0 and 255", ErrInvalidOption))
	}
	if minWidth < 0 || minWidth > maxWidth {
		return f.fail(fmt.Errorf("%w: auto size min width must be between 0 and the max width", ErrInvalidOption))
	}
	f.autoSize, f.autoSizeMax, f.autoSizeMin = enabled, maxWidth, minWidth

	return f
}

// RightToLeft makes xlsx sheets right to left (Arabic, Hebrew).
func (f *FastExcel) RightToLeft(enabled bool) *FastExcel {
	f.rightToLeft = enabled

	return f
}

func absPath(p string) string {
	if abs, err := filepath.Abs(p); err == nil {
		return abs
	}

	return p
}
