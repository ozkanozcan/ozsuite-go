// Package fastexcel imports and exports spreadsheets (xlsx, csv and ods)
// with a small fluent API and low memory use.
//
// It is the Go counterpart of the PHP package rap2hpoutre/fast-excel. The
// xlsx format is handled by github.com/xuri/excelize/v2, csv and ods by the
// standard library. The package needs no framework; the module
// laravelgo/fastexcel adds the Laravel Go integration.
//
// Export rows from a slice, a channel-like iterator or a database cursor:
//
//	x := fastexcel.New()
//	path, err := x.ExportFile("users.xlsx", fastexcel.NewSheet("", users))
//
// Import them back, as ordered rows keyed by the header row:
//
//	rows, err := fastexcel.New().ImportFile("users.xlsx")
//	for _, row := range rows {
//		fmt.Println(row.String("Name"))
//	}
//
// Rows are ordered ([Row]); a struct, a map, a slice of values or a Row can all
// be exported. Large files stream: export reads the source row by row and
// import can yield one row at a time with [FastExcel.ImportSeq].
package fastexcel
