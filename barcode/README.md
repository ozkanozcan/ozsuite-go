# barcode

1D, postal and 2D barcodes for Go as SVG, PNG and HTML: Code 128, GS1-128, Code 39, Code 93, EAN-13, EAN-8, EAN-2,
EAN-5, UPC-A, UPC-E, Interleaved and Standard 2 of 5, MSI, Codabar, Code 11, Pharmacode, POSTNET, PLANET, Royal Mail
(RMS4CC and KIX), Intelligent Mail, QR Code, Data Matrix, PDF417 and Aztec. Part of OzSuite for Go. It is the Go
counterpart of the PHP package [`milon/barcode`](https://github.com/milon/barcode) (`DNS1D` and `DNS2D`) and of the
`laravel-barcode` Rust crate, and it covers every type that package lists. No framework needed.

A community package, not an official Laravel package.

For Laravel Go (config from `.env`, service, template functions, response helpers, validation rule) use the adapter
module, see [laravelgo/barcode](../laravelgo/barcode).

**Laravel Go compatibility:** the adapter module [laravelgo/barcode](../laravelgo/barcode) requires Laravel Go v0.3.0
since v0.2.1.

## What does the work

The bar and module patterns come from [`github.com/boombuler/barcode`](https://github.com/boombuler/barcode) (MIT), the
mature Go barcode library. This package does not reimplement it. What it adds is the `milon/barcode`-like API and what
sits around the patterns:

- the UPC/EAN supplements, UPC-E, MSI, Code 11, Pharmacode, GS1-128 and the postal codes (POSTNET, PLANET, Royal Mail,
  KIX, Intelligent Mail, two-track Pharmacode), which the library lacks, written from the public specifications;
- the milon type names (`C128`, `EAN13`, `I25`, `QRCODE`, ...) and a fluent, immutable builder;
- strict validation before encoding, with typed errors that say which character or check digit is wrong;
- check digits that are verified when given and computed when missing (EAN-13, EAN-8, UPC-A, UPC-E, I25+, S25+, MSI+,
  Code 11, POSTNET, PLANET, RMS4CC, GS1 elements) and Codabar guard handling;
- the renderers: SVG, PNG, HTML (div bars), data URIs, colors, sizes, quiet zones, all with the standard library.

## Install

```shell
go get github.com/ozkanozcan/ozsuite-go/barcode
```

Requires Go 1.24 or newer. The only dependency is `github.com/boombuler/barcode` (MIT).

## Usage

```go
import "github.com/ozkanozcan/ozsuite-go/barcode"

svg, err := barcode.New(barcode.EAN13).
	ModuleWidth(2).
	Height(80).
	Foreground(barcode.MustColor("#111827")).
	SVG("400638133393") // the check digit 1 is computed

png, err := barcode.New(barcode.Code128).PNG("SKU-0042")
gs1, err := barcode.New(barcode.GS1128).SVG("(01)09501101530003(17)140704(10)AB-123")
mail, err := barcode.New(barcode.IMB).SVG("01234567094987654321-01234567891") // bars of four heights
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
| `PNGBase64(data)` | the PNG as raw base64 text, what `getBarcodePNG()` returns |
| `PNGDataURI(data)` | `data:image/png;base64,...` |
| `Image(data)` | `image.Image` (an `*image.Paletted`) |
| `HTML(data)` | absolutely positioned `<div>` bars, `getBarcodeHTML()` |
| `Encode(data)` | the validated module matrix and readable text, nothing drawn |
| `Validate(data)` | the error `Encode` would return, or nil |

SVG prints the readable text below a 1D code (turn it off with `ShowText(false)`; the Intelligent Mail barcode has no
text). PNG and HTML never print text,
because the standard library has no font.

### Options

| Method | Meaning | Default |
| --- | --- | --- |
| `ModuleWidth(px)` | narrowest bar (1D) or module size (2D), `$w` | 2 for 1D, 4 for 2D |
| `Height(px)` | bar height of 1D and postal codes, `$h` (2D codes ignore it); four-state bars use fractions of it | 60 |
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
| `EAN2` `EAN5` | `EAN2` `EAN5` | Exactly 2 or 5 digits: the supplement printed next to an EAN-13 or UPC-A. |
| `UPCE` | `UPCE` | 6, 7 or 8 digits (number system 0 or 1, check digit), or the 11 or 12 digits of a UPC-A that can be shortened. |
| `MSI` `MSI+` | `MSI` `MSIChecksum` | Digits; `MSI+` appends a modulo 11 check digit (two digits when the check value is 10). |
| `CODE11` | `Code11` | `0-9` and `-`; check digit C is added, and K from 10 characters on. |
| `PHARMA` | `Pharmacode` | An integer from 3 to 131070. |
| `PHARMA2T` | `Pharmacode2Track` | An integer from 4 to 64570080, drawn with bars of two heights. |
| `GS1-128` | `GS1128` | Application Identifiers as `(01)09501101530003(17)140704(10)AB-123`. Fixed length elements are checked (digits, length, GTIN/SSCC check digit, YYMMDD dates); variable length ones are closed with FNC1. Text shows the AIs in parentheses. |
| `POSTNET` `PLANET` | `Postnet` `Planet` | Digits; the check digit is always added. Two bar heights. |
| `RMS4CC` | `RMS4CC` | `0-9 A-Z` (lowercase is uppercased); start and stop bars and the check character are added. |
| `KIX` | `KIX` | `0-9 A-Z`; no start, stop or check character. |
| `IMB` | `IMB` | 20 digit tracking code (the second digit 0 to 4), optionally `-` and a 5, 9 or 11 digit routing code. 65 bars of four heights. |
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

Compared with the PHP package `milon/barcode`: every type of its `DNS1D` and `DNS2D` lists is supported (34 of 34),
estimated at 90 percent of the package's features. What is left out is storage and text in PNG.

| milon/barcode | Status |
| --- | --- |
| `DNS1D`: `C39`, `C39+`, `C39E`, `C39E+`, `C93` | Done. |
| `DNS1D`: `C128`, `C128A`, `C128B`, `C128C` | Done. The library picks the character sets, so a forced set only validates the data; the decoded text is identical. |
| `DNS1D`: `EAN8`, `EAN13`, `UPCA`, `S25`, `S25+`, `I25`, `I25+`, `CODABAR` | Done, with check digit verification and computation. |
| `DNS1D`: `EAN2`, `EAN5`, `UPCE` | Done. `UPCE` accepts 6, 7, 8, 11 and 12 digits. |
| `DNS1D`: `MSI`, `MSI+`, `CODE11`, `PHARMA`, `PHARMA2T` | Done. `MSI+` uses the IBM modulo 11 check, `CODE11` the C and K checks. |
| `DNS1D`: `POSTNET`, `PLANET`, `RMS4CC`, `KIX`, `IMB` | Done, drawn with bars of different heights. `IMB` matches the worked example of USPS-B-3200. |
| `DNS1D`: `GS1-128` | Done: Application Identifier syntax with validation, not the raw FNC1 characters. |
| `DNS2D`: `QRCODE`, `DATAMATRIX`, `PDF417` | Done. QR level is an option, not a `"QRCODE,H"` suffix. |
| `getBarcodeSVG`, `getBarcodePNG`, `getBarcodeHTML` | Done: `SVG`, `PNG` and `PNGBase64`, `HTML`. |
| `getBarcodePNGPath`, `setStorPath` | Not done: write the `PNG` bytes with `os.WriteFile`. |
| Width, height, color, `$showCode` arguments | Done as options. |
| Text below the bars in PNG | Not done (no font in the standard library). SVG prints it. |
| Aztec, Code 93 Extended | Extra, not in milon. |

Differences worth knowing: the text of `C39+`, `C39E+` and `C93` does not show the check characters (they are in the
bars); EAN, UPC and I25+/S25+ show the check digit. `Height` is ignored by 2D types, whose modules are square. The
four-state codes put one bar in every second module, so their quiet zone and widths follow `ModuleWidth` the same way.
GS1-128 is drawn through the library's Code 128 encoder, which chooses the character sets itself; the symbol is valid
but not always the shortest.

## Testing

```shell
go test ./...
```

The tests need no network. They check validation and check digits for every type, the structure of the patterns, the
bar heights of the four-state codes, and read every module of the PNG output back from its pixels. The release was also checked once, outside the repository,
by decoding the generated PNG files with the independent reader [gozxing](https://github.com/makiuchi-d/gozxing)
(Code 128, Code 39, Code 93, EAN-13, EAN-8, UPC-A, I25, Codabar, QR, Data Matrix, Aztec). The v0.2.0 types were
checked the same way where the reader supports them: UPC-E and GS1-128 (with FNC1 separators) decode back to the
expected numbers; the Intelligent Mail bars equal the USPS-B-3200 example; the Royal Mail character grid and the
POSTNET and PLANET check digits are tested against their specifications. EAN-2, EAN-5, MSI, Code 11 and the Pharmacodes
are tested against patterns computed from their specifications, not against a decoder.

## Credit

Barcode encoding by [boombuler/barcode](https://github.com/boombuler/barcode), MIT licensed. This module is not
affiliated with it or with `milon/barcode`.

## Support and custom work

This package is built and maintained by [Özkan Özcan](https://ozkanozcan.com). See it running in the
[live demo](https://godemo.ozkanozcan.com).

Need a fix sooner, a custom feature, a port of another Laravel package, or a project moved to Laravel Go?
[Hire me](https://ozkanozcan.com/laravel-rust/?utm_source=github&utm_medium=readme&utm_campaign=ozsuite-go-barcode): I reply within one working day.

## License

MIT.
