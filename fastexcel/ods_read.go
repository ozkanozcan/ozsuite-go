package fastexcel

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"strconv"
	"strings"
)

const (
	nsTable  = "urn:oasis:names:tc:opendocument:xmlns:table:1.0"
	nsOffice = "urn:oasis:names:tc:opendocument:xmlns:office:1.0"
	nsText   = "urn:oasis:names:tc:opendocument:xmlns:text:1.0"

	odsMaxRepeatedColumns = 1024
	odsMaxRepeatedRows    = 100000
)

type odsBook struct {
	zr     *zip.Reader
	closer io.Closer
}

func openODSFile(path string) (workbook, error) {
	zr, err := zip.OpenReader(path)
	if err != nil {
		return nil, err
	}

	return &odsBook{zr: &zr.Reader, closer: zr}, nil
}

func openODSBytes(data []byte) (workbook, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, err
	}

	return &odsBook{zr: zr}, nil
}

func (b *odsBook) close() error {
	if b.closer != nil {
		return b.closer.Close()
	}

	return nil
}

func isODSZip(path string, full []byte) bool {
	var zr *zip.Reader
	if full != nil {
		r, err := zip.NewReader(bytes.NewReader(full), int64(len(full)))
		if err != nil {
			return false
		}
		zr = r
	} else {
		r, err := zip.OpenReader(path)
		if err != nil {
			return false
		}
		defer func() { _ = r.Close() }()
		zr = &r.Reader
	}
	for _, f := range zr.File {
		if f.Name != "mimetype" {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return false
		}
		defer func() { _ = rc.Close() }()
		head, _ := io.ReadAll(io.LimitReader(rc, 256))

		return strings.Contains(string(head), "opendocument.spreadsheet")
	}

	return false
}

func (b *odsBook) content() (io.ReadCloser, error) {
	for _, f := range b.zr.File {
		if f.Name == "content.xml" {
			return f.Open()
		}
	}

	return nil, errors.New("fastexcel: ods file has no content.xml")
}

func attr(se xml.StartElement, space, local string) string {
	for _, a := range se.Attr {
		if a.Name.Local == local && (a.Name.Space == space || space == "") {
			return a.Value
		}
	}

	return ""
}

func (b *odsBook) names() ([]string, error) {
	rc, err := b.content()
	if err != nil {
		return nil, err
	}
	defer func() { _ = rc.Close() }()
	dec := xml.NewDecoder(rc)
	var names []string
	depth := 0 // table nesting: only top-level tables are sheets
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			return names, nil
		}
		if err != nil {
			return nil, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if t.Name.Space == nsTable && t.Name.Local == "table" {
				if depth == 0 {
					names = append(names, attr(t, nsTable, "name"))
				}
				depth++
			}
		case xml.EndElement:
			if t.Name.Space == nsTable && t.Name.Local == "table" {
				depth--
			}
		}
	}
}

func (b *odsBook) scan(sheet int, fn func(index int, cells []string) bool) error {
	rc, err := b.content()
	if err != nil {
		return err
	}
	defer func() { _ = rc.Close() }()
	dec := xml.NewDecoder(rc)

	tableNo, depth, index := -1, 0, 0
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch {
			case t.Name.Space == nsTable && t.Name.Local == "table":
				if depth == 0 {
					tableNo++
				}
				depth++
				if tableNo != sheet {
					if err := dec.Skip(); err != nil {
						return err
					}
					depth--
				}
			case tableNo == sheet && t.Name.Space == nsTable && t.Name.Local == "table-row":
				repeat := atoiDefault(attr(t, nsTable, "number-rows-repeated"), 1)
				cells, err := readODSRow(dec)
				if err != nil {
					return err
				}
				if len(cells) == 0 {
					index += repeat

					continue
				}
				for range min(repeat, odsMaxRepeatedRows) {
					index++
					if !fn(index, cells) {
						return nil
					}
				}
				if repeat > odsMaxRepeatedRows {
					index += repeat - odsMaxRepeatedRows
				}
			}
		case xml.EndElement:
			if t.Name.Space == nsTable && t.Name.Local == "table" {
				depth--
				if tableNo == sheet && depth == 0 {
					return nil
				}
			}
		}
	}
}

func atoiDefault(s string, def int) int {
	if n, err := strconv.Atoi(s); err == nil && n > 0 {
		return n
	}

	return def
}

// readODSRow reads the cells of a row whose start element was just consumed,
// through its end element. Trailing empty cells are dropped.
func readODSRow(dec *xml.Decoder) ([]string, error) {
	var cells []string
	pending := 0 // empty cells not yet appended (only needed when more content follows)
	for {
		tok, err := dec.Token()
		if err != nil {
			return nil, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if t.Name.Space != nsTable || (t.Name.Local != "table-cell" && t.Name.Local != "covered-table-cell") {
				if err := dec.Skip(); err != nil {
					return nil, err
				}

				continue
			}
			repeat := atoiDefault(attr(t, nsTable, "number-columns-repeated"), 1)
			value, err := readODSCell(dec, t)
			if err != nil {
				return nil, err
			}
			if value == "" {
				pending += repeat

				continue
			}
			for ; pending > 0 && len(cells) < odsMaxRepeatedColumns; pending-- {
				cells = append(cells, "")
			}
			pending = 0
			for range min(repeat, odsMaxRepeatedColumns) {
				cells = append(cells, value)
			}
		case xml.EndElement:
			return cells, nil
		}
	}
}

// readODSCell returns the value of a cell whose start element was consumed.
func readODSCell(dec *xml.Decoder, start xml.StartElement) (string, error) {
	vtype := attr(start, nsOffice, "value-type")
	var text strings.Builder
	paragraphs := 0
	inP := 0
	depth := 1
	for depth > 0 {
		tok, err := dec.Token()
		if err != nil {
			return "", err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			depth++
			if t.Name.Space != nsText {
				continue
			}
			switch t.Name.Local {
			case "p":
				if paragraphs > 0 {
					text.WriteByte('\n')
				}
				paragraphs++
				inP++
			case "s":
				text.WriteString(strings.Repeat(" ", atoiDefault(attr(t, nsText, "c"), 1)))
			case "tab":
				text.WriteByte('\t')
			case "line-break":
				text.WriteByte('\n')
			}
		case xml.EndElement:
			depth--
			if t.Name.Space == nsText && t.Name.Local == "p" {
				inP--
			}
		case xml.CharData:
			if inP > 0 {
				text.Write(t)
			}
		}
	}

	switch vtype {
	case "float", "percentage", "currency":
		if v := attr(start, nsOffice, "value"); v != "" {
			return v, nil
		}
	case "boolean":
		if v := attr(start, nsOffice, "boolean-value"); v != "" {
			return strings.ToUpper(v), nil
		}
	case "date":
		if v := attr(start, nsOffice, "date-value"); v != "" {
			return strings.Replace(v, "T", " ", 1), nil
		}
	case "time":
		if v := attr(start, nsOffice, "time-value"); v != "" {
			return v, nil
		}
	case "string":
		if v := attr(start, nsOffice, "string-value"); v != "" {
			return v, nil
		}
	}

	return text.String(), nil
}
