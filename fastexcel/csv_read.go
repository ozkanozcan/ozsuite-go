package fastexcel

import (
	"io"
	"os"
)

// csvBook reads a csv stream as one sheet named "Sheet1".
type csvBook struct {
	r    io.Reader
	file *os.File
	cfg  CSVConfig
}

func (f *FastExcel) openCSVFile(path string) (workbook, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}

	return &csvBook{r: file, file: file, cfg: f.csv}, nil
}

func (b *csvBook) names() ([]string, error) { return []string{"Sheet1"}, nil }

func (b *csvBook) scan(sheet int, fn func(index int, cells []string) bool) error {
	index := 0

	return csvScan(b.r, b.cfg, func(rec []string) bool {
		index++

		return fn(index, rec)
	})
}

func (b *csvBook) close() error {
	if b.file != nil {
		return b.file.Close()
	}

	return nil
}
