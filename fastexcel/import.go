package fastexcel

import (
	"bytes"
	"fmt"
	"io"
	"iter"
	"os"
	"strconv"
)

// SheetRows is the rows of one sheet.
type SheetRows struct {
	Name string
	Rows []Row
}

// ImportFile reads the selected sheet (the first by default) of a file. The
// format comes from the file name; without a known suffix the content is
// sniffed (zip with an OpenDocument mimetype is ods, any other zip is xlsx,
// everything else is csv).
//
// Cell values are text: numbers and dates come as formatted by the file (xlsx)
// or as stored (csv, ods). Use Row.Int, Row.Float and Row.Bool to convert.
// Rows read with a header row share their Keys slice, do not modify it.
func (f *FastExcel) ImportFile(path string) ([]Row, error) {
	if f.err != nil {
		return nil, f.err
	}
	wb, err := f.openPath(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = wb.close() }()

	return f.readSelected(wb)
}

// Import reads the selected sheet from a reader. With FormatUnknown the
// content is sniffed. xlsx and ods readers are read into memory first.
func (f *FastExcel) Import(r io.Reader, format Format) ([]Row, error) {
	if f.err != nil {
		return nil, f.err
	}
	wb, err := f.openReader(r, format)
	if err != nil {
		return nil, err
	}
	defer func() { _ = wb.close() }()

	return f.readSelected(wb)
}

// ImportSheetsFile reads every sheet of a file, in order, each with its name.
// A csv file has one sheet, named "Sheet1".
func (f *FastExcel) ImportSheetsFile(path string) ([]SheetRows, error) {
	if f.err != nil {
		return nil, f.err
	}
	wb, err := f.openPath(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = wb.close() }()

	return f.sheets(wb)
}

// ImportSheets reads every sheet from a reader.
func (f *FastExcel) ImportSheets(r io.Reader, format Format) ([]SheetRows, error) {
	if f.err != nil {
		return nil, f.err
	}
	wb, err := f.openReader(r, format)
	if err != nil {
		return nil, err
	}
	defer func() { _ = wb.close() }()

	return f.sheets(wb)
}

// ImportSeqFile yields the rows of the selected sheet one at a time, so a
// large file is never held in memory as rows. The file is closed when the
// loop ends or breaks. An error ends the sequence. Transpose is not supported
// and yields [ErrNotSupported].
func (f *FastExcel) ImportSeqFile(path string) iter.Seq2[Row, error] {
	return func(yield func(Row, error) bool) {
		if f.err != nil {
			yield(Row{}, f.err)

			return
		}
		if f.transpose {
			yield(Row{}, fmt.Errorf("%w: Transpose with a lazy import", ErrNotSupported))

			return
		}
		wb, err := f.openPath(path)
		if err != nil {
			yield(Row{}, err)

			return
		}
		defer func() { _ = wb.close() }()
		f.selected(wb)(yield)
	}
}

// ImportSeq is [FastExcel.ImportSeqFile] for a reader.
func (f *FastExcel) ImportSeq(r io.Reader, format Format) iter.Seq2[Row, error] {
	return func(yield func(Row, error) bool) {
		if f.err != nil {
			yield(Row{}, f.err)

			return
		}
		if f.transpose {
			yield(Row{}, fmt.Errorf("%w: Transpose with a lazy import", ErrNotSupported))

			return
		}
		wb, err := f.openReader(r, format)
		if err != nil {
			yield(Row{}, err)

			return
		}
		defer func() { _ = wb.close() }()
		f.selected(wb)(yield)
	}
}

func (f *FastExcel) readSelected(wb workbook) ([]Row, error) {
	rows, err := Collect(f.selected(wb))
	if err != nil {
		return nil, err
	}
	if f.transpose {
		rows = f.pivot(rows)
	}

	return rows, nil
}

// workbook reads rows of one file.
type workbook interface {
	names() ([]string, error)
	// scan calls fn with the 1-based row index and the cells of each row of
	// sheet (0-based) until fn returns false.
	scan(sheet int, fn func(index int, cells []string) bool) error
	close() error
}

func (f *FastExcel) openPath(path string) (workbook, error) {
	format := FormatFromName(path)
	if format == FormatUnknown {
		file, err := os.Open(path)
		if err != nil {
			return nil, err
		}
		head := make([]byte, 512)
		n, _ := io.ReadFull(file, head)
		_ = file.Close()
		format = sniff(path, head[:n], nil)
	}
	switch format {
	case FormatXLSX:
		return openXLSXFile(path)
	case FormatODS:
		return openODSFile(path)
	}

	return f.openCSVFile(path)
}

func (f *FastExcel) openReader(r io.Reader, format Format) (workbook, error) {
	if format == FormatCSV {
		return &csvBook{r: r, cfg: f.csv}, nil
	}
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}
	if format == FormatUnknown {
		format = sniff("", data, data)
	}
	switch format {
	case FormatXLSX:
		return openXLSXBytes(data)
	case FormatODS:
		return openODSBytes(data)
	}

	return &csvBook{r: bytes.NewReader(data), cfg: f.csv}, nil
}

// sniff decides the format of content without a trustworthy name. head is the
// start of the content; full is all of it when available (needed to look into
// a zip), otherwise the file at path is opened.
func sniff(path string, head, full []byte) Format {
	if len(head) < 2 || head[0] != 'P' || head[1] != 'K' {
		return FormatCSV
	}
	if isODSZip(path, full) {
		return FormatODS
	}

	return FormatXLSX
}

// ---- reading pipeline ----

func (f *FastExcel) sheets(wb workbook) ([]SheetRows, error) {
	names, err := wb.names()
	if err != nil {
		return nil, err
	}
	out := make([]SheetRows, 0, len(names))
	for i, name := range names {
		rows, err := f.readSheet(wb, i)
		if err != nil {
			return nil, err
		}
		out = append(out, SheetRows{Name: name, Rows: rows})
	}

	return out, nil
}

// selected yields the rows of the sheet chosen with Sheet or SheetName.
func (f *FastExcel) selected(wb workbook) iter.Seq2[Row, error] {
	return func(yield func(Row, error) bool) {
		names, err := wb.names()
		if err != nil {
			yield(Row{}, err)

			return
		}
		idx := f.sheetIndex - 1
		if f.sheetName != "" {
			idx = -1
			for i, n := range names {
				if n == f.sheetName {
					idx = i

					break
				}
			}
		}
		if idx < 0 || idx >= len(names) {
			yield(Row{}, fmt.Errorf("%w: %s", ErrSheetNotFound, f.describeSheet()))

			return
		}
		f.rowsOf(wb, idx)(yield)
	}
}

func (f *FastExcel) describeSheet() string {
	if f.sheetName != "" {
		return strconv.Quote(f.sheetName)
	}

	return "position " + strconv.Itoa(f.sheetIndex)
}

func (f *FastExcel) readSheet(wb workbook, idx int) ([]Row, error) {
	rows, err := Collect(f.rowsOf(wb, idx))
	if err != nil {
		return nil, err
	}
	if f.transpose {
		rows = f.pivot(rows)
	}

	return rows, nil
}

// pivot turns every column into a row whose first cell is the column name.
func (f *FastExcel) pivot(rows []Row) []Row {
	cols := 0
	var names []string
	for _, r := range rows {
		cols = max(cols, len(r.Values))
		if names == nil && r.Keys != nil {
			names = r.Keys
		}
	}
	out := make([]Row, 0, cols)
	for c := range cols {
		vals := make([]any, 0, len(rows)+1)
		if f.withHeader && c < len(names) {
			vals = append(vals, names[c])
		}
		for _, r := range rows {
			vals = append(vals, r.At(c))
		}
		out = append(out, Row{Values: vals})
	}

	return out
}

func (f *FastExcel) headerRowIndex() int {
	if f.headerRow > 0 {
		return f.headerRow
	}

	return f.startRow
}

func (f *FastExcel) firstDataRow() int {
	if !f.withHeader {
		return f.startRow
	}

	return max(f.startRow, f.headerRowIndex()+1)
}

// rowsOf applies start row, header row, limits, column filters and header
// normalization to the sheet's raw rows.
func (f *FastExcel) rowsOf(wb workbook, sheet int) iter.Seq2[Row, error] {
	return func(yield func(Row, error) bool) {
		var headers []string
		count := 0
		stopped := false
		err := wb.scan(sheet, func(index int, raw []string) bool {
			cells := f.pickCells(raw)
			if emptyCells(cells) {
				return true
			}
			if f.withHeader && index == f.headerRowIndex() {
				headers = f.uniqueHeaders(cells)

				return true
			}
			if index < f.firstDataRow() {
				return true
			}
			vals := cells
			if f.withHeader && headers != nil {
				switch {
				case len(vals) < len(headers):
					vals = append(vals, blanks(len(headers)-len(vals))...)
				case len(vals) > len(headers):
					vals = vals[:len(headers)]
				}
			}
			row := Row{Values: vals}
			if f.withHeader {
				row.Keys = headers
			}
			count++
			if !yield(row, nil) {
				stopped = true

				return false
			}

			return f.limitRows == 0 || count < f.limitRows
		})
		if err != nil && !stopped {
			yield(Row{}, err)
		}
	}
}

// pickCells applies OnlyColumns or LimitColumns to the raw cells.
func (f *FastExcel) pickCells(raw []string) []any {
	if f.onlyColumns != nil {
		out := make([]any, len(f.onlyColumns))
		for i, col := range f.onlyColumns {
			if col-1 < len(raw) {
				out[i] = raw[col-1]
			} else {
				out[i] = ""
			}
		}

		return out
	}
	if f.endColumn > 0 && len(raw) > f.endColumn {
		raw = raw[:f.endColumn]
	}
	out := make([]any, len(raw))
	for i, s := range raw {
		out[i] = s
	}

	return out
}

func emptyCells(cells []any) bool {
	for _, c := range cells {
		if s, ok := c.(string); ok && s != "" {
			return false
		}
	}

	return true
}

// uniqueHeaders makes header names usable as keys: an empty header becomes
// column_N (N is the sheet column, 1-based) and a repeated one gets a numeric
// suffix, so "Name", "Name_2".
func (f *FastExcel) uniqueHeaders(cells []any) []string {
	used := make(map[string]bool, len(cells))
	out := make([]string, len(cells))
	for i, c := range cells {
		h := valueString(c)
		if h == "" {
			col := i + 1
			if f.onlyColumns != nil && i < len(f.onlyColumns) {
				col = f.onlyColumns[i]
			}
			h = "column_" + strconv.Itoa(col)
		}
		base, suffix := h, 1
		for used[h] {
			suffix++
			h = base + "_" + strconv.Itoa(suffix)
		}
		used[h] = true
		out[i] = h
	}

	return out
}

func blanks(n int) []any {
	out := make([]any, n)
	for i := range out {
		out[i] = ""
	}

	return out
}
