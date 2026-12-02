# barcode

1D and 2D barcodes for Go as SVG, PNG and HTML: Code 128, Code 39, Code 93, EAN-13, EAN-8, UPC-A, Interleaved and
Standard 2 of 5, Codabar, QR Code, Data Matrix, PDF417 and Aztec. Part of OzSuite for Go. It is the Go counterpart of
the PHP package [`milon/barcode`](https://github.com/milon/barcode) (`DNS1D` and `DNS2D`) and of the
`laravel-barcode` Rust crate. No framework needed.

For Laravel Go (config from `.env`, service, template functions, response helpers, validation rule) use the adapter
module, see [laravelgo/barcode](../laravelgo/barcode). This is a community package, not an official Laravel package.

## What does the work

The bar and module patterns come from [`github.com/boombuler/barcode`](https://github.com/boombuler/barcode) (MIT), the
mature Go barcode library. This package does not reimplement it. What it adds is the `milon/barcode`-like API and what
sits around the patterns:

- the milon type names (`C128`, `EAN13`, `I25`, `QRCODE`, ...) and a fluent, immutable builder;
- strict validation before encoding, with typed errors that say which character or check digit is wrong;
- check digits that are verified when given and computed when missing (EAN-13, EAN-8, UPC-A, I25+, S25+), UPC-A
  (which the library lacks) and Codabar guard handling;
- the renderers: SVG, PNG, HTML (div bars), data URIs, colors, sizes, quiet zones, all with the standard library.

## Install

```shell
go get github.com/ozkanozcan/ozsuite-go/barcode
```

Requires Go 1.24 or newer. The only dependency is `github.com/boombuler/barcode`.

## Usage

```go
import "github.com/ozkanozcan/ozsuite-go/barcode"

svg, err := barcode.New(barcode.EAN13).
	ModuleWidth(2).
	Height(80).
	Foreground(barcode.MustColor("#111827")).
	SVG("400638133393") // the check digit 1 is computed

png, err := barcode.New(barcode.Code128).PNG("SKU-0042")
qr, err := barcode.New(barcode.QR).ErrorCorrection(barcode.LevelH).PNG("https://example.com")

uri, err := barcode.New(barcode.EAN8).SVGDataURI("9638507") // <img src="...">
html, err := barcode.New(barcode.Code39).HTML("ABC-123")   // <div> bars, like getBarcodeHTML()
```

A `Generator` is an immutable value: every option method returns a modified copy, so a configured generator can be
shared by many goroutines. `ParseType` reads names from configuration or user input (`"ean-13"`, `"C128"`, `"qr"`).

### Outputs

| Method | Result |
| --- | --- |
| `SVG(data)` | XML document, `getBarcodeSVG()` |
| `SVGInline(data)` | the `<svg>` element without the XML prolog, to put in HTML |
| `SVGDataURI(data)` | `data:image/svg+xml;base64,...` |
| `PNG(data)` | PNG bytes, `getBarcodePNG()` |
| `PNGDataURI(data)` | `data:image/png;base64,...` |
| `Image(data)` | `image.Image` (an `*image.Paletted`) |
| `HTML(data)` | absolutely positioned `<div>` bars, `getBarcodeHTML()` |
| `Encode(data)` | the validated module matrix and readable text, nothing drawn |
| `Validate(data)` | the error `Encode` would return, or nil |

SVG prints the readable text below a 1D code (turn it off with `ShowText(false)`). PNG and HTML never print text,
because the standard library has no font.

### Options

| Method | Meaning | Default |
| --- | --- | --- |
| `ModuleWidth(px)` | narrowest bar (1D) or module size (2D), `$w` | 2 for 1D, 4 for 2D |
| `Height(px)` | bar height of 1D codes, `$h` (2D codes ignore it) | 60 |
| `QuietZone(modules)` | empty space around the code | 10 for 1D, 4 for 2D |
| `Foreground(c)` | bar color, `$color` | black |
| `Background(c)` | background; `barcode.Transparent()` leaves it out | white |
| `ShowText(bool)` | text below the bars in SVG, `$showCode` | true |
| `ErrorCorrection(level)` | QR level `LevelL`, `LevelM`, `LevelQ`, `LevelH` | `LevelM` |
| `Security(0..8)` | PDF417 security level | 4 |

Colors come from `barcode.ParseColor("#rgb" | "#rrggbb" | "#rrggbbaa")`, `barcode.RGB(r, g, b)` or `MustColor`. A
size above `MaxPixels` (25 million pixels) fails with `ErrImageTooLarge`.

## Types

Names follow `milon/barcode`. `barcode.Types()` lists every type.

| Type | Constant | Data |
| --- | --- | --- |
| `C128` | `Code128` | ASCII 0 to 127, up to 80 characters, character sets chosen automatically. |
| `C128A` `C128B` `C128C` | `Code128A` `Code128B` `Code128C` | Data validated against one set (C: even number of digits). |
| `C39` | `Code39` | `0-9 A-Z - . space $ / + %`, lowercase is uppercased. |
| `C39+` | `Code39Checksum` | Code 39 plus a modulo 43 check character. |
| `C39E` `C39E+` | `Code39Ext` `Code39ExtChecksum` | Code 39 Extended: all ASCII, without and with check character. |
| `C93` | `Code93` | Same characters as Code 39, two check characters added. |
| `C93E` | `Code93Ext` | Code 93 Extended: all ASCII (not in milon). |
| `EAN13` | `EAN13` | 12 digits, or 13 with the check digit. |
| `EAN8` | `EAN8` | 7 digits, or 8 with the check digit. |
| `UPCA` | `UPCA` | 11 digits, or 12 with the check digit. |
| `I25` | `ITF` | An even number of digits. |
| `I25+` | `ITFChecksum` | An odd number of digits, a check digit is appended. |
| `S25` `S25+` | `Standard2of5` `Standard2of5Checksum` | Digits, without and with an appended check digit. |
| `CODABAR` | `Codabar` | `0-9 - $ : / . +`, between start and stop characters `A` to `D` (`A` is used when missing). |
| `QRCODE` | `QR` | Any text, four error correction levels. |
| `DATAMATRIX` | `DataMatrix` | Any text. |
| `PDF417` | `PDF417` | Any text, security level 0 to 8. |
| `AZTEC` | `Aztec` | Any text (not in milon). |

## Error handling

Bad data is a `*barcode.DataError`. Test it with `errors.Is`:

```go
_, err := barcode.New(barcode.EAN13).SVG("4006381333932")

errors.Is(err, barcode.ErrInvalidData) // always, for data a type cannot encode
errors.Is(err, barcode.ErrChecksum)    // also here; ErrInvalidCharacter and ErrInvalidLength likewise

var de *barcode.DataError
if errors.As(err, &de) {
	fmt.Println(de.Type, de.Position, de.Reason) // EAN13 -1 check digit is 2, expected 1
}
```

When the underlying library rejects data (for example more data than a QR code holds), `DataError.Err` holds its error
and `errors.Is` reaches it. Other sentinels: `ErrUnsupportedType` (unknown type, or a milon type listed below as not
implemented), `ErrInvalidColor`, `ErrInvalidOption` and `ErrImageTooLarge`. All errors have `Permanent() bool`, true,
because the same input cannot succeed on a retry.

## Coverage

Compared with the PHP package `milon/barcode`.

| milon/barcode | Status |
| --- | --- |
| `DNS1D`: `C39`, `C39+`, `C39E`, `C39E+`, `C93` | Supported. |
| `DNS1D`: `C128`, `C128A`, `C128B`, `C128C` | Supported. The library picks the character sets, so a forced set only validates the data; the decoded text is identical. |
| `DNS1D`: `EAN8`, `EAN13`, `UPCA`, `S25`, `S25+`, `I25`, `I25+`, `CODABAR` | Supported, with check digit verification and computation. |
| `DNS1D`: `EAN2`, `EAN5` (supplements), `UPCE` | Not supported. |
| `DNS1D`: `MSI`, `MSI+`, `CODE11`, `PHARMA`, `PHARMA2T` | Not supported. |
| `DNS1D`: `POSTNET`, `PLANET`, `RMS4CC`, `KIX`, `IMB` (postal codes) | Not supported. |
| `DNS2D`: `QRCODE`, `DATAMATRIX`, `PDF417` | Supported. QR level is an option, not a `"QRCODE,H"` suffix. |
| `getBarcodeSVG`, `getBarcodePNG`, `getBarcodeHTML` | Supported: `SVG`, `PNG`, `HTML`. |
| `getBarcodePNGPath`, `setStorPath` | Not supported: write the `PNG` bytes with `os.WriteFile`. |
| Width, height, color, `$showCode` arguments | Supported as options. |
| Text below the bars in PNG | Not supported (no font in the standard library). SVG prints it. |
| GS1-128 (FNC1) input | Not supported: data is limited to ASCII 0 to 127. |
| Aztec, Code 93 Extended | Extra, not in milon. |

Differences worth knowing: the text of `C39+`, `C39E+` and `C93` does not show the check characters (they are in the
bars); EAN, UPC and I25+/S25+ show the check digit. `Height` is ignored by 2D types, whose modules are square.

## Testing

```shell
go test ./...
```

The tests need no network. They check validation and check digits for every type, the structure of the patterns, and
read every module of the PNG output back from its pixels. The release was also checked once, outside the repository,
by decoding the generated PNG files with the independent reader [gozxing](https://github.com/makiuchi-d/gozxing)
(Code 128, Code 39, Code 93, EAN-13, EAN-8, UPC-A, I25, Codabar, QR, Data Matrix, Aztec).

## Credit

Barcode encoding by [boombuler/barcode](https://github.com/boombuler/barcode), MIT licensed. This module is not
affiliated with it or with `milon/barcode`.

## License

MIT.
