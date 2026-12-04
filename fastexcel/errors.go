package fastexcel

import "errors"

var (
	// ErrUnsupportedData means a value cannot be turned into rows.
	ErrUnsupportedData = errors.New("fastexcel: unsupported data")
	// ErrMultipleSheets means a format without sheets (csv) got more than one sheet.
	ErrMultipleSheets = errors.New("fastexcel: the format does not support multiple sheets, use xlsx or ods")
	// ErrUnknownFormat means the file type could not be determined.
	ErrUnknownFormat = errors.New("fastexcel: unknown file format")
	// ErrInvalidColumn means a column reference is neither a letter reference such as "AB" nor a number from 1.
	ErrInvalidColumn = errors.New("fastexcel: invalid column reference")
	// ErrInvalidOption means a setting is out of range.
	ErrInvalidOption = errors.New("fastexcel: invalid option")
	// ErrSheetNotFound means the selected sheet does not exist in the file.
	ErrSheetNotFound = errors.New("fastexcel: sheet not found")
	// ErrNotSupported means the option cannot be used with the chosen operation or format.
	ErrNotSupported = errors.New("fastexcel: not supported")
)
