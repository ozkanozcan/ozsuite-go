# Changelog

## v0.2.0

- Every type of milon/barcode is now supported. New 1D types: EAN-2 and EAN-5 supplements, UPC-E (from 6, 7 or 8
  digits or from a UPC-A that can be shortened), MSI Plessey (plain and with a modulo 11 check digit), Code 11,
  Pharmacode (`PHARMA`), GS1-128 (Application Identifiers in `(01)...(17)...` form, FNC1 separators, check digit and
  date validation).
- New postal and four-state types drawn with bars of different heights: POSTNET, PLANET, RMS4CC (with check
  character), KIX, the USPS Intelligent Mail barcode (IMB, checked against the worked example of USPS-B-3200) and the
  two-track Pharmacode (`PHARMA2T`).
- `PNGBase64` returns the PNG as raw base64 text, as milon's `getBarcodePNG()` does.
- `ParseType` reads the new names and aliases (`gs1128`, `ean128`, `pharmacode`, ...); only unknown names fail with
  `ErrUnsupportedType` now.
- The SVG, PNG and HTML renderers draw each bar at its own height; plain codes are unchanged.
- No new dependency.

## v0.1.0 - Initial release

- Go counterpart of the PHP package milon/barcode (DNS1D and DNS2D), built on
  github.com/boombuler/barcode.
- 1D types: Code 128 (auto, A, B, C), Code 39 (plain, check character,
  extended, extended with check character), Code 93 (plain and extended),
  EAN-13, EAN-8, UPC-A, Interleaved 2 of 5 (plain and with check digit),
  Standard 2 of 5 (plain and with check digit), Codabar.
- 2D types: QR Code (four error correction levels), Data Matrix, PDF417 (security
  levels 0 to 8) and Aztec.
- Outputs: SVG, inline SVG, PNG, image.Image, HTML (div bars) and data URIs, with
  module width, height, quiet zone, foreground and background colors.
- Strict validation with typed errors: ErrInvalidData (wrapping the library
  error), ErrInvalidCharacter, ErrInvalidLength, ErrChecksum, ErrUnsupportedType,
  ErrInvalidColor, ErrInvalidOption, ErrImageTooLarge and *DataError.
- Check digits are verified when given and computed when missing.
