# laravelgo/qrcode

QR codes for [Laravel Go](https://laravel.com/go): a fluent builder configured from `.env`, reachable from any context,
usable in views as inline SVG and as HTTP responses. A thin adapter over the framework-independent
[qrcode](../../qrcode) core module. Part of OzSuite for Go. It is the Laravel Go counterpart of the PHP package
[`simplesoftwareio/simple-qrcode`](https://github.com/SimpleSoftwareIO/simple-qrcode) and of the `laravel-qrcode` Rust
crate.

The QR matrix is computed by [`github.com/yeqown/go-qrcode/v2`](https://github.com/yeqown/go-qrcode) (MIT), which the core
module wraps through its root module only. The SVG and PNG are drawn with the standard library. The value this package
adds is the PHP-package-like API and the Laravel Go integration: settings from `.env`, a service with `From(ctx)`, view
functions and response helpers.

This is a community package, not an official Laravel package. Laravel Go is pre-1.0, so its API may change; all framework
code lives in this module, the core does not depend on it.

## Install

```shell
go get github.com/ozkanozcan/ozsuite-go/laravelgo/qrcode
```

Requires Go 1.27 and Laravel Go v0.1.0 or newer; tested with v0.3.0. List the package in `bootstrap/app.go`:

```go
import (
	laravel "go.laravel.com"

	"github.com/ozkanozcan/ozsuite-go/laravelgo/qrcode"
)

func Options() laravel.Options {
	return laravel.Options{
		Packages: []laravel.Package{qrcode.New()},
	}
}
```

`qrcode.New` accepts functions that change the settings after they are read from the environment:

```go
qrcode.New(func(cfg *qrcode.Config) { cfg.Size = 512; cfg.Foreground = qrcode.RGB(0x1d, 0x4e, 0xd8) })
```

## Configuration

Every setting is optional. Put the ones you want in `.env` (see [.env.example](.env.example)). `Register` returns an
error, so the application refuses to start, when a value is invalid.

| Variable | Default | Meaning |
| --- | --- | --- |
| `QRCODE_SIZE` | `300` | Image side in pixels, 1 to 8192. |
| `QRCODE_MARGIN` | `4` | Quiet zone in modules, 0 to 100. |
| `QRCODE_ERROR_CORRECTION` | `M` | `L`, `M`, `Q` or `H`. |
| `QRCODE_FOREGROUND` | `#000000` | Dark module color (`#rgb`, `#rrggbb`, `#rrggbbaa`). |
| `QRCODE_BACKGROUND` | `#ffffff` | Background color, `#ffffff00` for transparent. |
| `QRCODE_ENCODING` | `UTF-8` | `UTF-8`, `ISO-8859-1` or `ASCII`. |
| `QRCODE_STYLE` | `square` | Module shape, `square` or `dot`. |

The variable names match the Rust crate. Defaults differ from the PHP package on purpose: a 4 module quiet zone (the QR
specification) instead of 0, error correction `M` instead of `L`, and 300 pixels instead of 100.

## Using the builder

`qrcode.From(ctx)` returns a builder that starts from the configured defaults. It works with a request, a job's context
or any context of the application, and panics, like `laravel.ServicesOf`, when the package is not installed. A builder is
an immutable value, so changing one never affects another caller.

```go
svg, err := qrcode.From(r).Size(200).ForegroundHex("#1d4ed8").SVG("https://laravel.com/go")

png, err := qrcode.From(r).Size(400).PNG(qrcode.WiFi{SSID: "Office", Password: "s3cret"}.String())

logo, _ := os.ReadFile("logo.png")
png, err = qrcode.From(r).Size(500).Logo(logo).PNG("https://example.com") // level H is used automatically

uri, err := qrcode.From(r).PNGDataURI(qrcode.Geo(37.822214, -122.481769))
```

The adapter re-exports the core module's `Builder`, `Color`, `ErrorCorrection`, `Style`, `Encoding`, `Format`, `Matrix`,
`WiFi`, `VCard`, `BitcoinRequest` and `SizeError` types, the constants (`qrcode.High`, `qrcode.StyleDot`,
`qrcode.FormatPNG`, `qrcode.Transparent` and so on), the error sentinels and the payload helpers (`Email`, `Phone`, `SMS`,
`Geo`, `Bitcoin`, `URL`, `RGB`, `RGBA`, `ParseColor`). `qrcode.NewBuilder()` gives a builder with the built-in defaults,
ignoring `.env`. For the full option list, the PHP to Go table and the payload helpers read the
[core README](../../qrcode/README.md).

## Views

The package adds two functions to every view (`html/template`):

```html
{{qrcode .URL}}
{{qrcode .URL "size" 160 "color" "#1d4ed8"}}
<img src="{{qrcodeURI .URL "margin" 1}}" alt="QR code">
<img src="{{qrcodeURI .URL "format" "png"}}" alt="QR code">
```

`qrcode` inlines the `<svg>` element as markup, so it is not escaped. It holds only numbers and validated colors, so there
is nothing to inject. `qrcodeURI` returns a `data:` URI for an `<img src>`, SVG unless the `format` option says `png`.
Both take the text first, then key and value pairs that override the configured defaults:

| Option | Value |
| --- | --- |
| `size` | Pixels, a number. |
| `margin` | Modules, a number. |
| `ec` | `"L"`, `"M"`, `"Q"` or `"H"`. |
| `color` | Foreground, a hex string. |
| `background` | Background, a hex string. |
| `style` | `"square"` or `"dot"`. |
| `encoding` | `"UTF-8"`, `"ISO-8859-1"` or `"ASCII"`. |
| `format` | `qrcodeURI` only: `"svg"` or `"png"`. |

The text may be any value: a string, a byte slice or something with a `String()` method, such as `qrcode.WiFi`. A bad or
unknown option, or empty text, fails the render, so the page answers with an error.

`html/template` writes the `+` of `image/svg+xml` in the attribute as `&#43;`. Browsers read it back as `+`, so the image
works.

## Responses

Return an image straight from a handler:

```go
func Show(r *web.Request) *web.Response {
	return qrcode.SVGResponse(qrcode.From(r).Size(240), "https://laravel.com/go")
}

func ShowPNG(r *web.Request) *web.Response {
	return qrcode.PNGResponse(qrcode.From(r).Size(240), "https://laravel.com/go")
}
```

`SVGResponse` sends `image/svg+xml`, `PNGResponse` sends `image/png`, and `qrcode.Response(builder, text)` uses the
builder's own `Format`. A failure (empty text, text that does not fit, a PNG size below one pixel per module) becomes the
response `web.Fail` produces. To download instead of showing inline, render with `builder.PNG(text)` and pass the bytes
to `web.Attachment`.

## Error handling

Errors are the core module's sentinels, re-exported for `errors.Is`: `ErrEmptyData`, `ErrEncode`,
`ErrUnsupportedCharacter`, `ErrInvalidSize`, `ErrInvalidMargin`, `ErrInvalidVersion`, `ErrInvalidColor`,
`ErrInvalidOption`, `ErrSizeTooSmall` (a `*qrcode.SizeError`), `ErrInvalidLogo` and `ErrInvalidURL`. Option methods do not
return errors; the first bad value is returned when you render, or earlier by `builder.Validate()`.

## Coverage

What of `simplesoftwareio/simple-qrcode` this package covers.

| PHP package feature | Status |
| --- | --- |
| `size`, `margin`, `errorCorrection`, `color`, `backgroundColor`, `encoding` | Supported (UTF-8, ISO-8859-1, ASCII) |
| `format('svg')`, `format('png')` | Supported |
| `format('eps')` | Not supported |
| `style('square')`, `style('dot')` | Supported |
| `style('round')`, `eye`, `eyeColor`, `gradient` | Not supported |
| `merge`, `mergeString` | Supported for PNG output only |
| `email`, `phoneNumber`, `SMS`, `geo`, `wiFi`, `BTC` | Supported as functions |
| `generate($text, $filename)` | Not built in, write the returned bytes yourself |
| Service provider and config file | Supported: `.env` settings and `qrcode.From(ctx)` |
| Facade (`QrCode::...`) | Replaced by `qrcode.From(ctx)` |
| Blade (`{!! QrCode::...->generate() !!}`) | Supported as the `qrcode` and `qrcodeURI` view functions |
| `response(QrCode::...)` | Supported: `SVGResponse`, `PNGResponse`, `Response` |
| Extras not in the PHP package | vCard payload, forced QR version, `Matrix` access |

## Testing

The tests boot the real package with `laraveltest.New` and send requests to routes that use the view functions and the
response helpers. No network is used.

```go
client := laraveltest.New(t,
	laravel.Options{Packages: []laravel.Package{qrcode.New()}},
	laraveltest.Env(map[string]string{"QRCODE_SIZE": "128", "QRCODE_STYLE": "dot"}),
)
svg, err := qrcode.From(client.Context()).SVG("hello")
```

## License

MIT. The encoder library `github.com/yeqown/go-qrcode/v2` is MIT licensed too.
