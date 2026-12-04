package fastexcel

import (
	"fmt"
	"io"
	"iter"
	"math"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// Sheet is one sheet to export: an optional name and its rows.
type Sheet struct {
	// Name is the sheet name. Empty gives "Sheet1", "Sheet2", and so on.
	Name string
	// Rows yields the rows. See [Rows] and the From and Map helpers.
	Rows Source
}

// NewSheet builds a sheet from data accepted by [Rows].
func NewSheet(name string, data any) Sheet { return Sheet{Name: name, Rows: Rows(data)} }

// outCell is one prepared cell.
type outCell struct {
	value   any
	formula string
	style   Style
}

type outRow struct {
	cells  []outCell
	header bool
}

// ExportFile writes the sheets to a file and returns its absolute path. The
// format comes from the name: csv or ods by suffix, anything else is xlsx.
// With several sheets use xlsx or ods; csv returns [ErrMultipleSheets]. The
// file is removed again when the export fails.
func (f *FastExcel) ExportFile(path string, sheets ...Sheet) (string, error) {
	if f.err != nil {
		return "", f.err
	}
	format := exportFormat(path)
	if err := f.checkSheets(format, sheets); err != nil {
		return "", err
	}
	file, err := os.Create(path)
	if err != nil {
		return "", err
	}
	err = f.Export(file, format, sheets...)
	if cerr := file.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		_ = os.Remove(path)

		return "", err
	}

	return absPath(path), nil
}

// Export writes the sheets to w in the given format. Rows are read and written
// one at a time; xlsx is assembled by excelize's stream writer, which spills to
// temporary files for large sheets. An error from a source stops the export
// and is returned; w may already hold part of the file then.
func (f *FastExcel) Export(w io.Writer, format Format, sheets ...Sheet) error {
	if f.err != nil {
		return f.err
	}
	if err := f.checkSheets(format, sheets); err != nil {
		return err
	}
	switch format {
	case FormatXLSX:
		return f.writeXLSX(w, sheets)
	case FormatCSV:
		return f.writeCSV(w, sheets)
	case FormatODS:
		return f.writeODS(w, sheets)
	}

	return fmt.Errorf("%w: %v", ErrUnknownFormat, format)
}

// Validate reports, without writing anything, the errors an export of these
// sheets in this format would return up front: an invalid option, csv with
// several sheets, a duplicate sheet name. Web handlers use it to answer with
// an error status before a download starts.
func (f *FastExcel) Validate(format Format, sheets ...Sheet) error {
	if f.err != nil {
		return f.err
	}
	if format != FormatXLSX && format != FormatCSV && format != FormatODS {
		return fmt.Errorf("%w: %v", ErrUnknownFormat, format)
	}

	return f.checkSheets(format, sheets)
}

func (f *FastExcel) checkSheets(format Format, sheets []Sheet) error {
	if format == FormatCSV && len(sheets) > 1 {
		return ErrMultipleSheets
	}
	seen := map[string]bool{}
	for _, s := range sheets {
		if s.Name == "" {
			continue
		}
		key := strings.ToLower(s.Name)
		if seen[key] {
			return fmt.Errorf("%w: duplicate sheet name %q", ErrInvalidOption, s.Name)
		}
		seen[key] = true
	}

	return nil
}

func sheetName(s Sheet, i int) string {
	if s.Name != "" {
		return s.Name
	}

	return "Sheet" + strconv.Itoa(i+1)
}

// outRows applies the export options to a source: transpose, row limit,
// hidden columns, header, value formats and styles.
func (f *FastExcel) outRows(src Source) iter.Seq2[outRow, error] {
	return func(yield func(outRow, error) bool) {
		if src == nil {
			return
		}
		if f.transpose {
			src = f.transposed(src)
		}
		written := 0
		headerDone := false
		for row, err := range src {
			if err != nil {
				yield(outRow{}, err)

				return
			}
			row = f.hide(row)
			if f.withHeader && !headerDone && row.Keys != nil && !f.transpose {
				headerDone = true
				if !yield(f.headerRowOut(row.Keys), nil) {
					return
				}
			}
			headerDone = true
			if !yield(f.dataRowOut(row), nil) {
				return
			}
			written++
			if f.limitRows > 0 && written >= f.limitRows {
				return
			}
		}
	}
}

func (f *FastExcel) hide(row Row) Row {
	if !f.hideColumns || row.Keys == nil {
		return row
	}
	keys := make([]string, 0, len(row.Keys))
	vals := make([]any, 0, len(row.Values))
	for i, v := range row.Values {
		if i < len(row.Keys) && strings.HasPrefix(row.Keys[i], f.hidePrefix) {
			continue
		}
		if i < len(row.Keys) {
			keys = append(keys, row.Keys[i])
		}
		vals = append(vals, v)
	}

	return Row{Keys: keys, Values: vals}
}

func (f *FastExcel) transposed(src Source) Source {
	return func(yield func(Row, error) bool) {
		var all []Row
		var names []string
		for row, err := range src {
			if err != nil {
				yield(Row{}, err)

				return
			}
			if names == nil && row.Keys != nil {
				names = row.Keys
			}
			all = append(all, f.hide(row))
		}
		if names != nil {
			names = f.hide(Row{Keys: names, Values: make([]any, len(names))}).Keys
		}
		cols := 0
		for _, r := range all {
			cols = max(cols, len(r.Values))
		}
		for c := range cols {
			vals := make([]any, 0, len(all)+1)
			if f.withHeader && c < len(names) {
				vals = append(vals, names[c])
			}
			for _, r := range all {
				vals = append(vals, r.At(c))
			}
			if !yield(Row{Values: vals}, nil) {
				return
			}
		}
	}
}

func (f *FastExcel) headerRowOut(keys []string) outRow {
	out := outRow{header: true, cells: make([]outCell, len(keys))}
	for i, k := range keys {
		var st Style
		if f.headerStyle != nil {
			st = *f.headerStyle
		}
		if i < len(f.headerColumnStyles) {
			st = mergeStyle(st, f.headerColumnStyles[i])
		}
		out.cells[i] = outCell{value: k, style: st}
	}

	return out
}

func (f *FastExcel) dataRowOut(row Row) outRow {
	out := outRow{cells: make([]outCell, len(row.Values))}
	for i, v := range row.Values {
		var st Style
		if f.rowsStyle != nil {
			st = *f.rowsStyle
		}
		if i < len(f.columnStyles) {
			st = mergeStyle(st, f.columnStyles[i])
		}
		key := ""
		if i < len(row.Keys) {
			key = row.Keys[i]
		}
		out.cells[i] = f.makeCell(v, key, st)
	}

	return out
}

func (f *FastExcel) makeCell(v any, key string, st Style) outCell {
	if c, ok := v.(Cell); ok {
		if c.Style != nil {
			st = mergeStyle(st, *c.Style)
		}
		if c.Formula != "" {
			return outCell{formula: strings.TrimPrefix(c.Formula, "="), style: st}
		}
		v = c.Value
	}
	v = normalizeValue(v)

	format, ok := f.columnFormats[key]
	if !ok && f.stringValues {
		format = AsString
	}
	switch format {
	case AsString:
		switch n := v.(type) {
		case int64, float64:
			v = valueString(n)
		}
	case AsNumber:
		if s, isStr := v.(string); isStr {
			if i, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64); err == nil {
				v = i
			} else if fl, err := strconv.ParseFloat(strings.TrimSpace(s), 64); err == nil && !math.IsNaN(fl) && !math.IsInf(fl, 0) {
				v = fl
			}
		}
	}

	if s, isStr := v.(string); isStr && !f.escapeFormulas && len(s) > 1 && s[0] == '=' {
		return outCell{formula: s[1:], style: st}
	}

	return outCell{value: v, style: st}
}

// normalizeValue maps the Go types a row can hold to string, int64, float64,
// bool, time.Time or nil. Anything else is written as its fmt text.
func normalizeValue(v any) any {
	switch t := v.(type) {
	case nil:
		return nil
	case string, bool, time.Time:
		return t
	case int:
		return int64(t)
	case int8:
		return int64(t)
	case int16:
		return int64(t)
	case int32:
		return int64(t)
	case int64:
		return t
	case uint:
		return uintValue(uint64(t))
	case uint8:
		return int64(t)
	case uint16:
		return int64(t)
	case uint32:
		return int64(t)
	case uint64:
		return uintValue(t)
	case float32:
		f, _ := strconv.ParseFloat(strconv.FormatFloat(float64(t), 'g', -1, 32), 64)

		return finite(f)
	case float64:
		return finite(t)
	case *time.Time:
		if t == nil {
			return nil
		}

		return *t
	case time.Duration:
		return t.String()
	case []byte:
		return string(t)
	case fmt.Stringer:
		return t.String()
	case error:
		return t.Error()
	}

	return fmt.Sprint(v)
}

func uintValue(u uint64) any {
	if u > math.MaxInt64 {
		return strconv.FormatUint(u, 10)
	}

	return int64(u)
}

func finite(f float64) any {
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return ""
	}

	return f
}

// mergeStyle layers over on top of base: every field over sets wins.
func mergeStyle(base, over Style) Style {
	if over.Bold {
		base.Bold = true
	}
	if over.Italic {
		base.Italic = true
	}
	if over.Underline {
		base.Underline = true
	}
	if over.Strike {
		base.Strike = true
	}
	if over.Wrap {
		base.Wrap = true
	}
	if over.Border {
		base.Border = true
	}
	if over.FontName != "" {
		base.FontName = over.FontName
	}
	if over.FontSize != 0 {
		base.FontSize = over.FontSize
	}
	if over.FontColor != "" {
		base.FontColor = over.FontColor
	}
	if over.BackgroundColor != "" {
		base.BackgroundColor = over.BackgroundColor
	}
	if over.HAlign != "" {
		base.HAlign = over.HAlign
	}
	if over.VAlign != "" {
		base.VAlign = over.VAlign
	}
	if over.NumberFormat != "" {
		base.NumberFormat = over.NumberFormat
	}
	if over.BorderColor != "" {
		base.BorderColor = over.BorderColor
	}

	return base
}

// cellText is the text a cell has in csv and ods.
func cellText(c outCell) string {
	if c.formula != "" {
		return "=" + c.formula
	}

	return valueString(c.value)
}

// ---- auto size ----

type widthTracker struct {
	widths map[int]float64
}

func (w *widthTracker) measure(row outRow) {
	if w.widths == nil {
		w.widths = map[int]float64{}
	}
	for i, c := range row.cells {
		if c.style.Wrap {
			continue
		}
		width := displayLength(c) * fontScale(c.style)
		if width > w.widths[i] {
			w.widths[i] = width
		}
	}
}

func fontScale(s Style) float64 {
	scale := 1.0
	if s.Bold {
		scale = 1.08
	}
	if s.FontSize > 0 {
		scale *= s.FontSize / DefaultFontSize
	}

	return scale
}

func displayLength(c outCell) float64 {
	if c.formula != "" {
		return float64(utf8.RuneCountInString(c.formula) + 1)
	}
	switch v := c.value.(type) {
	case nil:
		return 0
	case bool:
		if v {
			return 4
		}

		return 5
	case int64, float64:
		return float64(len(valueString(v)))
	case time.Time:
		if v.Hour() == 0 && v.Minute() == 0 && v.Second() == 0 {
			return 10
		}

		return 19
	case string:
		longest := 0
		for line := range strings.SplitSeq(v, "\n") {
			longest = max(longest, utf8.RuneCountInString(strings.TrimRight(line, "\r")))
		}

		return float64(longest)
	}

	return float64(utf8.RuneCountInString(valueString(c.value)))
}

// width returns the final width of column i, or 0 for "leave the default".
func (f *FastExcel) width(w float64) float64 {
	if w <= 0 {
		return 0
	}
	w = min(max(w+2, f.autoSizeMin), f.autoSizeMax)

	return math.Round(w*100) / 100
}
