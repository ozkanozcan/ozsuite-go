package fastexcel

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/ianaindex"
)

var utf8BOM = []byte{0xEF, 0xBB, 0xBF}

// csvEncoding resolves an encoding name. nil means UTF-8 (no conversion).
func csvEncoding(name string) (encoding.Encoding, error) {
	n := strings.ToUpper(strings.TrimSpace(name))
	if n == "" || n == "UTF-8" || n == "UTF8" {
		return nil, nil
	}
	enc, err := ianaindex.IANA.Encoding(name)
	if err != nil || enc == nil {
		return nil, fmt.Errorf("%w: unsupported csv encoding %q", ErrInvalidOption, name)
	}

	return enc, nil
}

func (f *FastExcel) writeCSV(w io.Writer, sheets []Sheet) error {
	enc, err := csvEncoding(f.csv.Encoding)
	if err != nil {
		return err
	}
	out := w
	if enc != nil {
		out = enc.NewEncoder().Writer(w)
	}
	bw := bufio.NewWriterSize(out, 32*1024)
	if f.csv.BOM && enc == nil {
		if _, err := bw.Write(utf8BOM); err != nil {
			return err
		}
	}
	if len(sheets) > 0 {
		var line []byte
		for or, err := range f.outRows(sheets[0].Rows) {
			if err != nil {
				return err
			}
			line = line[:0]
			for i, c := range or.cells {
				if i > 0 {
					line = utf8.AppendRune(line, f.csv.Delimiter)
				}
				line = f.appendCSVField(line, cellText(c))
			}
			line = append(line, '\n')
			if _, err := bw.Write(line); err != nil {
				return err
			}
		}
	}

	return bw.Flush()
}

func (f *FastExcel) appendCSVField(dst []byte, s string) []byte {
	d, q := f.csv.Delimiter, f.csv.Enclosure
	if s == "" {
		return dst
	}
	if !strings.ContainsRune(s, d) && !strings.ContainsRune(s, q) && !strings.ContainsAny(s, "\r\n") {
		return append(dst, s...)
	}
	dst = utf8.AppendRune(dst, q)
	for _, r := range s {
		if r == q {
			dst = utf8.AppendRune(dst, q)
		}
		dst = utf8.AppendRune(dst, r)
	}

	return utf8.AppendRune(dst, q)
}

// csvScan reads delimited text and calls fn with each record. fn returns false to stop.
func csvScan(r io.Reader, cfg CSVConfig, fn func(rec []string) bool) error {
	enc, err := csvEncoding(cfg.Encoding)
	if err != nil {
		return err
	}
	in := r
	if enc != nil {
		in = enc.NewDecoder().Reader(r)
	}
	br := bufio.NewReaderSize(in, 64*1024)
	if head, _ := br.Peek(3); bytes.Equal(head, utf8BOM) {
		_, _ = br.Discard(3)
	}

	var (
		rec     []string
		field   strings.Builder
		inQuote bool
		quoted  bool
		started bool // anything read on this record
	)
	flushField := func() {
		rec = append(rec, field.String())
		field.Reset()
		quoted = false
	}
	flushRecord := func() bool {
		flushField()
		out := rec
		rec = nil
		started = false

		return fn(out)
	}

	for {
		ch, _, err := br.ReadRune()
		if errors.Is(err, io.EOF) {
			if started || inQuote {
				flushRecord()
			}

			return nil
		}
		if err != nil {
			return err
		}
		started = true
		switch {
		case inQuote:
			if ch == cfg.Enclosure {
				next, _, perr := br.ReadRune()
				if perr == nil && next == cfg.Enclosure {
					field.WriteRune(ch)
				} else {
					inQuote = false
					if perr == nil {
						_ = br.UnreadRune()
					}
				}
			} else {
				field.WriteRune(ch)
			}
		case ch == cfg.Enclosure && field.Len() == 0 && !quoted:
			inQuote, quoted = true, true
		case ch == cfg.Delimiter:
			flushField()
		case ch == '\n':
			if !flushRecord() {
				return nil
			}
		case ch == '\r':
			if next, _, perr := br.ReadRune(); perr == nil && next != '\n' {
				_ = br.UnreadRune()
			}
			if !flushRecord() {
				return nil
			}
		default:
			field.WriteRune(ch)
		}
	}
}
