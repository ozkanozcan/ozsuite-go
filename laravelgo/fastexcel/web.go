package fastexcel

import (
	"io"
	"path/filepath"
	"strings"

	core "github.com/ozkanozcan/ozsuite-go/fastexcel"
	"go.laravel.com/web"
)

// Download answers with the sheets as a browser download named name. The
// format comes from the name: csv or ods by suffix, anything else is xlsx.
// csv is streamed row by row; xlsx and ods are assembled as they are written
// to the response. Invalid options, or several sheets for csv, give the error
// response web.Fail produces before anything is sent. Like PHP's download()
// it returns a streamed response, so the file is never held in memory as a
// whole by this package.
//
//	return fastexcel.Download(fastexcel.From(r), "users.xlsx", fastexcel.NewSheet("Users", users))
func Download(x *FastExcel, name string, sheets ...Sheet) *web.Response {
	format := core.FormatFromName(name)
	if format == core.FormatUnknown {
		format = core.FormatXLSX
	}
	if err := x.Validate(format, sheets...); err != nil {
		return web.Fail(err)
	}

	return web.StreamDownload(name, func(w io.Writer) error {
		return x.Export(w, format, sheets...)
	}).WithHeader("Content-Type", format.ContentType())
}

// UploadFormat returns the format of an uploaded file: by the client's file
// name when its suffix is known, else FormatUnknown, which makes the import
// sniff the content.
func UploadFormat(u *web.Upload) Format {
	if u == nil {
		return core.FormatUnknown
	}

	return core.FormatFromName(strings.ToLower(filepath.Base(u.Name)))
}

// ImportUpload reads the selected sheet of an uploaded file. Uploads are
// stored under a temporary name, so the format comes from the client's file
// name, with a fallback to sniffing the content. Validate the upload (size,
// type) before importing; a spreadsheet can be large once expanded.
//
//	form, _ := web.Validate[ImportForm](r)
//	rows, err := fastexcel.ImportUpload(fastexcel.From(r), form.File)
func ImportUpload(x *FastExcel, u *web.Upload) ([]Row, error) {
	file, err := u.Open()
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }()

	return x.Import(file, UploadFormat(u))
}

// ImportUploadSheets reads every sheet of an uploaded file.
func ImportUploadSheets(x *FastExcel, u *web.Upload) ([]SheetRows, error) {
	file, err := u.Open()
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }()

	return x.ImportSheets(file, UploadFormat(u))
}
