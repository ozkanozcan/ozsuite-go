// Package barcode generates 1D, postal and 2D barcodes as PNG, SVG and HTML,
// with typed validation errors and an API modelled on the PHP package
// milon/barcode (DNS1D and DNS2D). Every type of that package is supported.
//
// The bar and module patterns of the common types come from
// github.com/boombuler/barcode. This package adds the milon-style type names
// (C128, EAN13, I25, QRCODE, ...), the types the library lacks (EAN-2, EAN-5,
// UPC-E, MSI, Code 11, Pharmacode, GS1-128, POSTNET, PLANET, Royal Mail, KIX
// and Intelligent Mail), strict input validation with typed errors, check
// digit handling, colors, sizing, and the SVG, PNG, HTML and data URI
// renderers, all with the standard library.
//
// A [Generator] is an immutable value: every option method returns a modified
// copy, so a configured generator can be shared between goroutines.
//
//	svg, err := barcode.New(barcode.EAN13).
//		ModuleWidth(2).
//		Height(80).
//		Foreground(barcode.MustColor("#111827")).
//		SVG("400638133393") // the check digit 1 is computed
//
//	png, err := barcode.New(barcode.QR).ErrorCorrection(barcode.LevelH).PNG("https://example.com")
//
// Errors can be tested with errors.Is against [ErrInvalidData],
// [ErrUnsupportedType] and the other sentinels, and with errors.As against
// [*DataError]. It is a community package, not an official Laravel package.
package barcode
