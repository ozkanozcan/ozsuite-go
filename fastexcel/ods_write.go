package fastexcel

import (
	"archive/zip"
	"bufio"
	"io"
	"strconv"
	"strings"
	"time"
)

const odsManifest = `<?xml version="1.0" encoding="UTF-8"?>
<manifest:manifest xmlns:manifest="urn:oasis:names:tc:opendocument:xmlns:manifest:1.0" manifest:version="1.2">
<manifest:file-entry manifest:full-path="/" manifest:version="1.2" manifest:media-type="application/vnd.oasis.opendocument.spreadsheet"/>
<manifest:file-entry manifest:full-path="content.xml" manifest:media-type="text/xml"/>
</manifest:manifest>`

const odsHeader = `<?xml version="1.0" encoding="UTF-8"?>
<office:document-content xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0" xmlns:table="urn:oasis:names:tc:opendocument:xmlns:table:1.0" xmlns:text="urn:oasis:names:tc:opendocument:xmlns:text:1.0" office:version="1.2"><office:body><office:spreadsheet>`

const odsMime = "application/vnd.oasis.opendocument.spreadsheet"

// writeODS writes a minimal OpenDocument spreadsheet: values, no styles.
func (f *FastExcel) writeODS(w io.Writer, sheets []Sheet) error {
	zw := zip.NewWriter(w)
	// The mimetype entry must be first and stored, so readers can sniff it.
	mt, err := zw.CreateHeader(&zip.FileHeader{Name: "mimetype", Method: zip.Store})
	if err != nil {
		return err
	}
	if _, err := io.WriteString(mt, odsMime); err != nil {
		return err
	}
	man, err := zw.Create("META-INF/manifest.xml")
	if err != nil {
		return err
	}
	if _, err := io.WriteString(man, odsManifest); err != nil {
		return err
	}
	cw, err := zw.Create("content.xml")
	if err != nil {
		return err
	}
	bw := bufio.NewWriterSize(cw, 32*1024)
	_, _ = bw.WriteString(odsHeader)
	if len(sheets) == 0 {
		sheets = []Sheet{{}}
	}
	for i, sh := range sheets {
		_, _ = bw.WriteString(`<table:table table:name="` + xmlEscape(sheetName(sh, i)) + `">`)
		for or, err := range f.outRows(sh.Rows) {
			if err != nil {
				return err
			}
			_, _ = bw.WriteString("<table:table-row>")
			for _, c := range or.cells {
				writeODSCell(bw, c)
			}
			_, _ = bw.WriteString("</table:table-row>")
		}
		_, _ = bw.WriteString("</table:table>")
	}
	_, _ = bw.WriteString("</office:spreadsheet></office:body></office:document-content>")
	if err := bw.Flush(); err != nil {
		return err
	}

	return zw.Close()
}

func writeODSCell(bw *bufio.Writer, c outCell) {
	if c.formula != "" {
		writeODSString(bw, "="+c.formula)

		return
	}
	switch v := c.value.(type) {
	case nil:
		_, _ = bw.WriteString("<table:table-cell/>")
	case int64, float64:
		s := valueString(v)
		_, _ = bw.WriteString(`<table:table-cell office:value-type="float" office:value="` + s + `"><text:p>` + s + `</text:p></table:table-cell>`)
	case bool:
		s := strconv.FormatBool(v)
		_, _ = bw.WriteString(`<table:table-cell office:value-type="boolean" office:boolean-value="` + s + `"><text:p>` + strings.ToUpper(s) + `</text:p></table:table-cell>`)
	case time.Time:
		_, _ = bw.WriteString(`<table:table-cell office:value-type="date" office:date-value="` + v.Format("2006-01-02T15:04:05") + `"><text:p>` + formatTime(v) + `</text:p></table:table-cell>`)
	default:
		writeODSString(bw, valueString(v))
	}
}

func writeODSString(bw *bufio.Writer, s string) {
	if s == "" {
		_, _ = bw.WriteString("<table:table-cell/>")

		return
	}
	_, _ = bw.WriteString(`<table:table-cell office:value-type="string">`)
	for line := range strings.SplitSeq(strings.ReplaceAll(s, "\r\n", "\n"), "\n") {
		_, _ = bw.WriteString("<text:p>" + xmlEscape(line) + "</text:p>")
	}
	_, _ = bw.WriteString("</table:table-cell>")
}

func xmlEscape(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r == '&':
			b.WriteString("&amp;")
		case r == '<':
			b.WriteString("&lt;")
		case r == '>':
			b.WriteString("&gt;")
		case r == '"':
			b.WriteString("&quot;")
		case r == '\t', r >= 0x20 && r <= 0xD7FF, r >= 0xE000 && r <= 0xFFFD, r >= 0x10000 && r <= 0x10FFFF:
			b.WriteRune(r)
		}
	}

	return b.String()
}
