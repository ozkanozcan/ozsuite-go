package fastexcel

import (
	"bytes"

	"github.com/xuri/excelize/v2"
)

type xlsxBook struct {
	file *excelize.File
}

func openXLSXFile(path string) (workbook, error) {
	file, err := excelize.OpenFile(path)
	if err != nil {
		return nil, err
	}

	return &xlsxBook{file: file}, nil
}

func openXLSXBytes(data []byte) (workbook, error) {
	file, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}

	return &xlsxBook{file: file}, nil
}

func (b *xlsxBook) names() ([]string, error) { return b.file.GetSheetList(), nil }

func (b *xlsxBook) scan(sheet int, fn func(index int, cells []string) bool) error {
	names := b.file.GetSheetList()
	rows, err := b.file.Rows(names[sheet])
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	index := 0
	for rows.Next() {
		index++
		cells, err := rows.Columns()
		if err != nil {
			return err
		}
		if !fn(index, cells) {
			return nil
		}
	}

	return rows.Error()
}

func (b *xlsxBook) close() error { return b.file.Close() }
