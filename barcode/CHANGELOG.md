# Changelog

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
