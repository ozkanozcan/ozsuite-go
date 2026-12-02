# Changelog

## v0.1.0 - Initial release

- Laravel Go adapter of the barcode core module: `barcode.New()` package with `Register`, `From(ctx)` and a
  `Service` that hands out generators with the configured defaults.
- Defaults from `BARCODE_TYPE`, `BARCODE_WIDTH`, `BARCODE_HEIGHT`, `BARCODE_MARGIN`, `BARCODE_FOREGROUND`,
  `BARCODE_BACKGROUND`, `BARCODE_SHOW_TEXT` and `BARCODE_EC_LEVEL`; a malformed value stops the application from
  starting with an error that wraps `ErrInvalidConfig`.
- Template functions `barcode` (inline SVG), `barcodeURI` (SVG data URI), `barcodePNG` (PNG data URI) and
  `barcodeHTML` (div bars), with name and value options.
- `SVGResponse` and `PNGResponse` helpers with the right content type; invalid data answers 422.
- `barcode.Valid{Type: ...}` validation rule.
- Re-exports of the core types, type constants and sentinel errors.
