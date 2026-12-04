package fastexcel

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Row is one spreadsheet row: values in column order, with optional column
// names. Rows read from a file with a header row carry the headers as Keys; a
// row without Keys is positional. Keys, when set, has the same length as Values.
type Row struct {
	// Keys are the column names (the header row), or nil for a positional row.
	Keys []string
	// Values are the cell values, in column order.
	Values []any
}

// NewRow builds a keyed row from alternating names and values:
//
//	fastexcel.NewRow("Name", "Ada", "Age", 36)
//
// A name that is not a string is formatted with fmt. An odd trailing name gets a nil value.
func NewRow(pairs ...any) Row {
	r := Row{}
	for i := 0; i < len(pairs); i += 2 {
		key, ok := pairs[i].(string)
		if !ok {
			key = fmt.Sprint(pairs[i])
		}
		var value any
		if i+1 < len(pairs) {
			value = pairs[i+1]
		}
		r.Keys = append(r.Keys, key)
		r.Values = append(r.Values, value)
	}

	return r
}

// ListRow builds a positional row, without column names.
func ListRow(values ...any) Row { return Row{Values: values} }

// Len returns the number of cells.
func (r Row) Len() int { return len(r.Values) }

// Get returns the value of the first column with the given name.
func (r Row) Get(key string) (any, bool) {
	if i := slices.Index(r.Keys, key); i >= 0 && i < len(r.Values) {
		return r.Values[i], true
	}

	return nil, false
}

// At returns the value at a 0-based position, or nil when out of range.
func (r Row) At(i int) any {
	if i < 0 || i >= len(r.Values) {
		return nil
	}

	return r.Values[i]
}

// String returns the cell as text. A missing column or a nil cell is "".
func (r Row) String(key string) string {
	v, _ := r.Get(key)

	return valueString(v)
}

// Int parses the cell as an integer. It fails for a missing column or text that is not a whole number.
func (r Row) Int(key string) (int64, error) {
	v, ok := r.Get(key)
	if !ok {
		return 0, fmt.Errorf("fastexcel: no column %q", key)
	}
	switch n := v.(type) {
	case int:
		return int64(n), nil
	case int64:
		return n, nil
	case float64:
		return int64(n), nil
	}

	return strconv.ParseInt(strings.TrimSpace(valueString(v)), 10, 64)
}

// Float parses the cell as a number.
func (r Row) Float(key string) (float64, error) {
	v, ok := r.Get(key)
	if !ok {
		return 0, fmt.Errorf("fastexcel: no column %q", key)
	}
	switch n := v.(type) {
	case int:
		return float64(n), nil
	case int64:
		return float64(n), nil
	case float64:
		return n, nil
	}

	return strconv.ParseFloat(strings.TrimSpace(valueString(v)), 64)
}

// Bool parses the cell as a boolean: TRUE, true, 1, yes (any case) are true.
func (r Row) Bool(key string) bool {
	switch strings.ToLower(strings.TrimSpace(r.String(key))) {
	case "true", "1", "yes", "y":
		return true
	}

	return false
}

// Map returns the row as a map from column name to value. Positional rows
// use the 1-based column letters as names ("A", "B", ...).
func (r Row) Map() map[string]any {
	m := make(map[string]any, len(r.Values))
	for i, v := range r.Values {
		m[r.name(i)] = v
	}

	return m
}

func (r Row) name(i int) string {
	if i < len(r.Keys) {
		return r.Keys[i]
	}

	return ColumnLetters(i + 1)
}

func valueString(v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return t
	case time.Time:
		return formatTime(t)
	case Cell:
		return valueString(t.Value)
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64)
	case float32:
		return strconv.FormatFloat(float64(t), 'f', -1, 32)
	case bool:
		if t {
			return "1"
		}

		return ""
	}

	return fmt.Sprint(v)
}

func formatTime(t time.Time) string {
	return t.Format("2006-01-02 15:04:05")
}

// Cell is a value with its own style, or a formula. Use it as a row value
// when one cell needs formatting that the column or row style does not give.
type Cell struct {
	// Value is the cell value, any value a row can hold. Ignored when Formula is set.
	Value any
	// Style overrides the column and row styles for this cell. Nil keeps them.
	Style *Style
	// Formula is an Excel formula such as "SUM(A1:A3)" (a leading "=" is allowed).
	// It is written as a live formula in xlsx; csv and ods get the formula text.
	Formula string
}

// StyledCell returns a cell with a style.
func StyledCell(value any, style Style) Cell { return Cell{Value: value, Style: &style} }

// FormulaCell returns a live formula cell.
func FormulaCell(formula string) Cell { return Cell{Formula: formula} }

// ColumnLetters converts a 1-based column index to its letters: 1 is "A", 27 is "AA".
func ColumnLetters(n int) string {
	if n < 1 {
		return ""
	}
	var b []byte
	for n > 0 {
		n--
		b = append([]byte{byte('A' + n%26)}, b...)
		n /= 26
	}

	return string(b)
}

// ColumnIndex resolves a column reference to its 1-based index. Both 8 and
// "H" give 8, "AA" gives 27. The ref can be an int, an unsigned int, or a
// string holding digits or letters.
func ColumnIndex(ref any) (int, error) {
	switch c := ref.(type) {
	case int:
		if c < 1 {
			return 0, fmt.Errorf("%w: [%d] must be greater than zero", ErrInvalidColumn, c)
		}

		return c, nil
	case string:
		s := strings.ToUpper(strings.TrimSpace(c))
		if s == "" {
			return 0, fmt.Errorf("%w: [%s]", ErrInvalidColumn, c)
		}
		if n, err := strconv.Atoi(s); err == nil {
			return ColumnIndex(n)
		}
		idx := 0
		for _, ch := range s {
			if ch < 'A' || ch > 'Z' {
				return 0, fmt.Errorf("%w: [%s]", ErrInvalidColumn, c)
			}
			idx = idx*26 + int(ch-'A') + 1
		}

		return idx, nil
	}

	return 0, fmt.Errorf("%w: use a column letter or a 1-based index", ErrInvalidColumn)
}
