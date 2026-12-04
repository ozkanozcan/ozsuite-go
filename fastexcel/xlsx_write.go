package fastexcel

import (
	"fmt"
	"io"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/xuri/excelize/v2"
)

const (
	dateTimeFormat = "yyyy-mm-dd hh:mm:ss"
	dateFormat     = "yyyy-mm-dd"
)

type styleCache struct {
	file *excelize.File
	ids  map[Style]int
}

func (c *styleCache) id(s Style) (int, error) {
	if s.IsZero() {
		return 0, nil
	}
	if id, ok := c.ids[s]; ok {
		return id, nil
	}
	es, err := excelizeStyle(s)
	if err != nil {
		return 0, err
	}
	id, err := c.file.NewStyle(es)
	if err != nil {
		return 0, fmt.Errorf("fastexcel: style: %w", err)
	}
	c.ids[s] = id

	return id, nil
}

func hexColor(in string) (string, error) {
	h := strings.TrimPrefix(strings.TrimSpace(in), "#")
	if len(h) == 3 {
		h = string([]byte{h[0], h[0], h[1], h[1], h[2], h[2]})
	}
	if len(h) != 6 {
		return "", fmt.Errorf("%w: color %q must be hex like #RRGGBB", ErrInvalidOption, in)
	}
	if _, err := strconv.ParseUint(h, 16, 32); err != nil {
		return "", fmt.Errorf("%w: color %q must be hex like #RRGGBB", ErrInvalidOption, in)
	}

	return "#" + strings.ToUpper(h), nil
}

var (
	hAligns = map[string]string{"left": "left", "center": "center", "right": "right", "fill": "fill", "justify": "justify"}
	vAligns = map[string]string{"top": "top", "center": "center", "bottom": "bottom", "justify": "justify"}
)

func excelizeStyle(s Style) (*excelize.Style, error) {
	es := &excelize.Style{}
	if s.Bold || s.Italic || s.Underline || s.Strike || s.FontName != "" || s.FontSize > 0 || s.FontColor != "" {
		font := &excelize.Font{Bold: s.Bold, Italic: s.Italic, Strike: s.Strike, Family: s.FontName, Size: s.FontSize}
		if s.Underline {
			font.Underline = "single"
		}
		if s.FontColor != "" {
			c, err := hexColor(s.FontColor)
			if err != nil {
				return nil, err
			}
			font.Color = c
		}
		es.Font = font
	}
	if s.BackgroundColor != "" {
		c, err := hexColor(s.BackgroundColor)
		if err != nil {
			return nil, err
		}
		es.Fill = excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{c}}
	}
	if s.Wrap || s.HAlign != "" || s.VAlign != "" {
		al := &excelize.Alignment{WrapText: s.Wrap}
		if s.HAlign != "" {
			h, ok := hAligns[strings.ToLower(s.HAlign)]
			if !ok {
				return nil, fmt.Errorf("%w: horizontal alignment %q", ErrInvalidOption, s.HAlign)
			}
			al.Horizontal = h
		}
		if s.VAlign != "" {
			v, ok := vAligns[strings.ToLower(s.VAlign)]
			if !ok {
				return nil, fmt.Errorf("%w: vertical alignment %q", ErrInvalidOption, s.VAlign)
			}
			al.Vertical = v
		}
		es.Alignment = al
	}
	if s.NumberFormat != "" {
		nf := s.NumberFormat
		es.CustomNumFmt = &nf
	}
	if s.Border {
		color := "#000000"
		if s.BorderColor != "" {
			c, err := hexColor(s.BorderColor)
			if err != nil {
				return nil, err
			}
			color = c
		}
		for _, side := range []string{"left", "right", "top", "bottom"} {
			es.Border = append(es.Border, excelize.Border{Type: side, Color: color, Style: 1})
		}
	}

	return es, nil
}

func (f *FastExcel) writeXLSX(w io.Writer, sheets []Sheet) error {
	file := excelize.NewFile()
	defer func() { _ = file.Close() }()
	styles := &styleCache{file: file, ids: map[Style]int{}}

	if len(sheets) == 0 {
		sheets = []Sheet{{}}
	}
	for i, sh := range sheets {
		name := sheetName(sh, i)
		if i == 0 {
			if name != "Sheet1" {
				if err := file.SetSheetName("Sheet1", name); err != nil {
					return fmt.Errorf("fastexcel: sheet %q: %w", name, err)
				}
			}
		} else if _, err := file.NewSheet(name); err != nil {
			return fmt.Errorf("fastexcel: sheet %q: %w", name, err)
		}
		if f.rightToLeft {
			rtl := true
			if err := file.SetSheetView(name, 0, &excelize.ViewOptions{RightToLeft: &rtl}); err != nil {
				return err
			}
		}
		if err := f.writeXLSXSheet(file, styles, name, sh); err != nil {
			return err
		}
	}

	return file.Write(w)
}

func (f *FastExcel) writeXLSXSheet(file *excelize.File, styles *styleCache, name string, sh Sheet) error {
	sw, err := file.NewStreamWriter(name)
	if err != nil {
		return err
	}
	rowNum := 0
	put := func(or outRow) error {
		rowNum++
		cells, err := f.xlsxCells(styles, or)
		if err != nil {
			return err
		}
		axis, err := excelize.CoordinatesToCellName(1, rowNum)
		if err != nil {
			return err
		}

		return sw.SetRow(axis, cells)
	}

	if f.autoSize {
		// Column widths must be set before the first row, so one sheet is buffered.
		var buffered []outRow
		var tracker widthTracker
		for or, err := range f.outRows(sh.Rows) {
			if err != nil {
				return err
			}
			tracker.measure(or)
			buffered = append(buffered, or)
		}
		for _, col := range slices.Sorted(maps.Keys(tracker.widths)) {
			width := tracker.widths[col]
			if w := f.width(width); w > 0 {
				if err := sw.SetColWidth(col+1, col+1, w); err != nil {
					return err
				}
			}
		}
		for _, or := range buffered {
			if err := put(or); err != nil {
				return err
			}
		}

		return sw.Flush()
	}

	for or, err := range f.outRows(sh.Rows) {
		if err != nil {
			return err
		}
		if err := put(or); err != nil {
			return err
		}
	}

	return sw.Flush()
}

func (f *FastExcel) xlsxCells(styles *styleCache, or outRow) ([]any, error) {
	cells := make([]any, len(or.cells))
	for i, c := range or.cells {
		st := c.style
		if t, ok := c.value.(time.Time); ok && st.NumberFormat == "" {
			if t.Hour() == 0 && t.Minute() == 0 && t.Second() == 0 && t.Nanosecond() == 0 {
				st.NumberFormat = dateFormat
			} else {
				st.NumberFormat = dateTimeFormat
			}
		}
		id, err := styles.id(st)
		if err != nil {
			return nil, err
		}
		cell := excelize.Cell{StyleID: id, Value: c.value, Formula: c.formula}
		if c.formula != "" {
			cell.Value = nil
		}
		if id == 0 && c.formula == "" {
			cells[i] = c.value

			continue
		}
		cells[i] = cell
	}

	return cells, nil
}
