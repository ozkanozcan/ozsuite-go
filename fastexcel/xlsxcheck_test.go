package fastexcel_test

import (
	"testing"

	"github.com/xuri/excelize/v2"
)

func openExcelize(t *testing.T, path string) *excelize.File {
	t.Helper()
	f, err := excelize.OpenFile(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.Close() })

	return f
}

func cellType(t *testing.T, f *excelize.File, sheet, axis string) string {
	t.Helper()
	typ, err := f.GetCellType(sheet, axis)
	if err != nil {
		t.Fatal(err)
	}
	switch typ {
	case excelize.CellTypeSharedString, excelize.CellTypeInlineString:
		return "string"
	case excelize.CellTypeNumber, excelize.CellTypeUnset:
		return "number"
	case excelize.CellTypeBool:
		return "bool"
	}

	return "other"
}
