# qrcode

QR code generation for Go with a fluent, PHP-package-like API: size, margin, error correction, colors, module style,
text encoding, SVG and PNG output, a logo merge, data URIs and helpers for emails, phone numbers, SMS, Wi-Fi, geo
locations, Bitcoin and vCards. Part of OzSuite for Go. It is the Go counterpart of the PHP package
[`simplesoftwareio/simple-qrcode`](https://github.com/SimpleSoftwareIO/simple-qrcode) and of the `laravel-qrcode` Rust
crate.

The QR matrix is computed by [`github.com/yeqown/go-qrcode/v2`](https://github.com/yeqown/go-qrcode) (MIT), used
through its root module only. SVG and PNG are drawn here with the standard library (`image/png`), so none of that
library's image writer modules are pulled in. What this package adds is the API on top and the Laravel Go integration
in the adapter module, see [laravelgo/qrcode](../laravelgo/qrcode).

This is a community package, not an official Laravel package.

**Laravel Go compatibility:** the adapter module [laravelgo/qrcode](../laravelgo/qrcode) requires Laravel Go v0.3.0
since v0.1.1.

## Install

```shell
go get github.com/ozkanozcan/ozsuite-go/qrcode
```

Requires Go 1.24 or newer. The dependencies are `go-qrcode/v2`, its `reedsolomon` and `golang.org/x/text`.

## Usage

```go
import "github.com/ozkanozcan/ozsuite-go/qrcode"

svg, err := qrcode.New().
	Size(256).
	Margin(2).
	ErrorCorrection(qrcode.High).
	ForegroundHex("#1d4ed8").
	Style(qrcode.StyleDot).
	SVG("https://laravel.com/go")

png, err := qrcode.New().Size(400).PNG(qrcode.WiFi{SSID: "Office", Password: "s3cret"}.String())

// Logo in the middle of a PNG. Error correction rises to H automatically.
logo, _ := os.ReadFile("logo.png")
withLogo, err := qrcode.New().Size(500).Logo(logo).PNG("https://example.com")

// <img src="data:image/png;base64,...">
uri, err := qrcode.New().PNGDataURI("https://example.com")
```

A `Builder` is an immutable value: every option method returns a changed copy, so a configured builder can be shared
between goroutines and reused. Option methods do not return errors. A bad value (an invalid color string, a size out of
range) is remembered and returned by the render methods and by `Validate()`.

Defaults differ from the PHP package on purpose: a 4 module quiet zone (the QR specification) instead of 0, error
correction `M` instead of `L`, and 300 pixels instead of 100.

PNG output is exactly `Size` pixels square: modules use the largest whole-pixel scale that fits and leftover pixels widen
the quiet zone. A size below one pixel per module is a `*SizeError`. SVG scales to any size. Without a logo a PNG is a
two-color image, stored at one bit per pixel.

### PHP to Go

| PHP | Go |
| --- | --- |
| `QrCode::size(200)` | `.Size(200)` |
| `->margin(2)` | `.Margin(2)` |
| `->errorCorrection('H')` | `.ErrorCorrection(qrcode.High)` |
| `->color(255, 0, 0)` | `.Foreground(qrcode.RGB(255, 0, 0))` or `.ForegroundHex("#ff0000")` |
| `->backgroundColor(255, 255, 255)` | `.Background(...)` or `.BackgroundHex(...)`, `qrcode.Transparent` for none |
| `->style('dot')` | `.Style(qrcode.StyleDot)` |
| `->encoding('ISO-8859-1')` | `.Encoding(qrcode.EncodingISO88591)` |
| `->format('png')->generate($text)` | `.Format(qrcode.FormatPNG).Generate(text)`, or `.PNG(text)` |
| `->generate($text)` (SVG) | `.SVG(text)`, `.SVGInline(text)` for HTML |
| `->generate($text, $file)` | `.Write(w, text)` or `os.WriteFile(path, out, 0o644)` |
| `->merge($file, .3)` | `.Logo(bytes).LogoRatio(0.3)` |
| `->mergeString($data, .3)` | `.Logo(data).LogoRatio(0.3)` |
| `base64_encode(...)` into an `<img>` | `.DataURI(text)`, `.SVGDataURI(text)`, `.PNGDataURI(text)` |
| (none) | `.Version(5)`, `.Matrix(text)` |

### Data helpers

| PHP | Go |
| --- | --- |
| `QrCode::email($to, $subject, $body)` | `qrcode.Email(to, subject, body)` |
| `QrCode::phoneNumber($n)` | `qrcode.Phone(n)` |
| `QrCode::SMS($n, $msg)` | `qrcode.SMS(n, msg)` |
| `QrCode::geo($lat, $lon)` | `qrcode.Geo(lat, lon)` |
| `QrCode::wiFi([...])` | `qrcode.WiFi{SSID: ..., Password: ..., Encryption: ..., Hidden: true}.String()` |
| `QrCode::BTC($addr, $amount)` | `qrcode.Bitcoin(addr, qrcode.BitcoinRequest{Amount: "0.01"})` |
| (none) | `qrcode.VCard{FirstName: ..., LastName: ...}.String()`, `qrcode.URL(s)` |

Every helper returns the string that a phone turns into an action; pass it to any render method. Empty optional parts are
left out and values are percent-encoded. `SMS` keeps the PHP package's `sms:<number>&body=<message>` form. `WiFi` hides
the password from `%#v` output. `URL` only validates (absolute http or https) and returns the trimmed string.

## Coverage

What of `simplesoftwareio/simple-qrcode` this module covers.

| PHP package feature | Status |
| --- | --- |
| `size`, `margin`, `errorCorrection` | Supported |
| `color`, `backgroundColor` (with alpha) | Supported |
| `format('svg')`, `format('png')` | Supported |
| `format('eps')` | Not supported |
| `style('square')`, `style('dot')` | Supported. Finder patterns stay square in dot style |
| `style('round')`, `eye(...)`, `eyeColor(...)` | Not supported |
| `gradient(...)` | Not supported |
| `encoding(...)` | UTF-8, ISO-8859-1 and ASCII only |
| `merge`, `mergeString` | Supported for PNG output (PNG, JPEG or GIF logo, ratio up to 0.3). SVG ignores the logo. No absolute-size mode |
| `generate($text, $filename)` | Not built in, use `Write` or `os.WriteFile` |
| `email`, `phoneNumber`, `SMS`, `geo`, `wiFi`, `BTC` | Supported as functions |
| Facade, Blade directives, service provider | Not applicable in core. See the Laravel Go adapter |
| Extras not in the PHP package | `Version`, `Matrix`, `VCard`, `URL`, data URI helpers |

## Errors

Every error matches a sentinel with `errors.Is`:

| Sentinel | Meaning |
| --- | --- |
| `ErrEmptyData` | Nothing to encode. |
| `ErrEncode` | The data does not fit the version and level, or the encoder failed. |
| `ErrUnsupportedCharacter` | The chosen encoding cannot represent a character. |
| `ErrInvalidSize`, `ErrInvalidMargin`, `ErrInvalidVersion` | An option is out of range (`MaxSize`, `MaxMargin`, 1 to 40). |
| `ErrInvalidColor`, `ErrInvalidOption` | A color or option string was not recognised. |
| `ErrSizeTooSmall` | A PNG would get less than one pixel per module. The value is a `*SizeError` with `Size` and `Minimum`. |
| `ErrInvalidLogo` | The logo is unreadable, larger than 4096 by 4096 pixels or its ratio is out of range. |
| `ErrInvalidURL` | `URL` was given something that is not an absolute http or https URL. |

## Testing

```shell
go test ./...
```

The tests render SVG and PNG, read the modules back from the output and run them through a small QR decoder written for
the tests (versions 1 and 2), which checks the text, the mode, the version and the error correction level in the format
information. They also check the finder, timing and dark module patterns, the PNG size and pixels, the logo area and the
errors, and compare golden outputs in `testdata`. The golden files pin the encoder library's version: after upgrading
`go-qrcode`, review the diff and run `go test -update`. The tests need no network and no external decoder. During
development the PNG output was also scanned with an independent decoder ([gozxing](https://github.com/makiuchi-d/gozxing))
for UTF-8, long, dotted, colored, logo and Wi-Fi codes.

## Support and custom work

This package is built and maintained by [Özkan Özcan](https://ozkanozcan.com). See it running in the
[live demo](https://godemo.ozkanozcan.com).

Need a fix sooner, a custom feature, a port of another Laravel package, or a project moved to Laravel Go?
[Hire me](https://ozkanozcan.com/laravel-rust/?utm_source=github&utm_medium=readme&utm_campaign=ozsuite-go-qrcode): I reply within one working day.

## License

MIT. The encoder library `github.com/yeqown/go-qrcode/v2` is MIT licensed too.
