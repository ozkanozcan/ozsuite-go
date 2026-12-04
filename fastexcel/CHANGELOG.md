# Changelog

## v0.1.0

- `FastExcel` with chainable options and sticky option errors (`Err`, returned by the next import or export), `Clone`.
- Export to xlsx (streamed with excelize), csv and ods: `ExportFile` (format from the file name, removes the file on
  failure), `Export` (to an `io.Writer`) and `Validate`.
- Sources of rows: slices, maps, structs (`excel` or `json` tags), `Row`, `RowConverter`, iterators and database
  cursors (`FromSlice`, `FromSeq`, `FromSeq2`, `MapSlice`, `MapSeq`, `MapSeq2`, `Rows`, `ToRow`, `Collect`).
- Multiple sheets with names, `LimitRows`, `HideColumnsPrefixedWith`, `Transpose`, `RightToLeft`.
- Styles for xlsx: `HeaderStyle`, `RowsStyle`, `HeaderColumnStyles`, `ColumnStyles`, per cell `StyledCell`, `FormulaCell`,
  automatic date formats, `AutoSizeColumns`.
- Value handling: `StringValues`, `ColumnFormat` (`AsString`, `AsNumber`), `EscapeFormulas`.
- Import from xlsx, csv and ods: `ImportFile`, `Import`, `ImportSheetsFile`, `ImportSheets`, and the streaming
  `ImportSeqFile` and `ImportSeq`. Options `Sheet`, `SheetName`, `WithoutHeaders`, `StartRow`, `HeaderRow`, `LimitRows`,
  `LimitColumns`, `OnlyColumns`, `Transpose`; empty and duplicate headers are made unique. Format sniffing for files
  without a known suffix.
- csv dialect with `ConfigureCSV` and `SetCSV`: delimiter, enclosure, any IANA charset, optional BOM.
- `Row` accessors (`String`, `Int`, `Float`, `Bool`, `Map`, `Get`, `At`), `ColumnIndex` and `ColumnLetters`.
