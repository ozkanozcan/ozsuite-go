# laravelgo/barcode

Barcodes and QR codes for [Laravel Go](https://laravel.com/go): Code 128, GS1-128, Code 39, Code 93, EAN-13, EAN-8,
EAN-2, EAN-5, UPC-A, UPC-E, Interleaved and Standard 2 of 5, MSI, Codabar, Code 11, Pharmacode, POSTNET, PLANET, Royal
Mail, KIX, Intelligent Mail, QR Code, Data Matrix, PDF417 and Aztec as SVG, PNG and HTML, every type of milon/barcode. A thin adapter
over the framework-independent [barcode](../../barcode) core module. Part of OzSuite for Go.

It is the Laravel Go counterpart of the PHP package [`milon/barcode`](https://github.com/milon/barcode) (`DNS1D` and
`DNS2D`): milon-style type names, defaults from `.env`, template functions in place of the facade, response helpers and a
validation rule. This is a community package, not an official Laravel package. Laravel Go is pre-1.0, so its API may
change; all framework code lives in this module and the core does not depend on it.

The barcode patterns come from [boombuler/barcode](https://github.com/boombuler/barcode) (MIT) and from tables written
from the public specifications (in the core module). This package adds the PHP-package-like API and the Laravel Go
integration.

## Install

```shell
go get github.com/ozkanozcan/ozsuite-go/laravelgo/barcode
```

Requires Go 1.27 and Laravel Go v0.1.0 or newer; tested with v0.3.0. List the package in `bootstrap/app.go`:

```go
import (
	laravel "go.laravel.com"

	"github.com/ozkanozcan/ozsuite-go/laravelgo/barcode"
)

func Options() laravel.Options {
	return laravel.Options{
		Packages: []laravel.Package{barcode.New()},
	}
}
```

`barcode.New` accepts functions that change the defaults after they are read from the environment:

```go
barcode.New(func(cfg *barcode.Config) { cfg.Type = barcode.EAN13; cfg.Height = 80 })
```

## Configuration

Every setting is optional (see [.env.example](.env.example)). `Register` returns an error, so the application refuses
to start, when a value is malformed: an unknown type, a color that is not hex, a number that is not a number.

| Variable | Default | Meaning |
| --- | --- | --- |
| `BARCODE_TYPE` | `C128` | Default type, see the [core README](../../barcode/README.md#types). |
| `BARCODE_WIDTH` | automatic | Width of the narrowest bar (1D) or one module (2D) in pixels: 2 for 1D, 4 for 2D. |
| `BARCODE_HEIGHT` | `60` | Bar height of 1D codes in pixels. |
| `BARCODE_MARGIN` | automatic | Quiet zone in modules: 10 for 1D, 4 for 2D. |
| `BARCODE_FOREGROUND` | `#000000` | Bar color (`#rgb`, `#rrggbb`, `#rrggbbaa`). |
| `BARCODE_BACKGROUND` | `#ffffff` | Background color, `#ffffff00` for transparent. |
| `BARCODE_SHOW_TEXT` | `true` | Print the code below the bars in SVG output. |
| `BARCODE_EC_LEVEL` | `M` | QR error correction level: `L`, `M`, `Q`, `H`. |

## Use in a handler

`From(ctx)` returns the service. It hands out generators that start from the configured defaults. A request is a
context, so pass it directly:

```go
func label(r *web.Request) *web.Response {
	g := barcode.From(r).For(barcode.EAN13) // defaults, with this type
	return barcode.SVGResponse(g, r.PathValue("code"))
}

func qr(r *web.Request) *web.Response {
	g := barcode.From(r).For(barcode.QR).ErrorCorrection(barcode.LevelH).ModuleWidth(6)
	return barcode.PNGResponse(g, "https://example.com/orders/"+r.PathValue("id"))
}
```

`SVGResponse` sends `image/svg+xml` and `PNGResponse` sends `image/png`. Invalid data (a wrong check digit, a letter in
an EAN) answers 422 Unprocessable Content (API clients get the reason in the JSON body), so an invalid barcode is never drawn; a misconfigured type
is a server error.

Without a response, use the generator directly (it is the core `Generator`, see the
[core README](../../barcode/README.md) for every output and option):

```go
svg, err := barcode.From(ctx).Generator().SVGInline("SKU-0042")
uri, err := barcode.From(ctx).For(barcode.EAN8).PNGDataURI("9638507")
```

## Use in views

The package adds five template functions to every view. They start from the configured defaults, take the data and then
name and value pairs (Go templates have no named arguments):

```html
{{barcode .Product.SKU}}
{{barcode .Product.SKU "type" "C39" "height" 40 "color" "#111827"}}
<img src="{{barcodeURI .Product.EAN "type" "EAN13" "text" false}}" alt="EAN">
<img src="{{barcodePNG .Order.URL "type" "QRCODE" "level" "H" "width" 5}}" alt="QR">
{{barcodeHTML .Product.SKU "type" "C128"}}
{{barcode .Shipment.Label "type" "GS1-128"}}
<img src="data:image/png;base64,{{barcodeBase64 .Shipment.Zip "type" "POSTNET"}}" alt="ZIP">
```

| Function | Output |
| --- | --- |
| `barcode` | the `<svg>` element, inlined |
| `barcodeURI` | SVG `data:` URI for `<img src>` |
| `barcodePNG` | PNG `data:` URI for `<img src>` |
| `barcodeBase64` | raw base64 PNG without a prefix, like milon's `getBarcodePNG()` |
| `barcodeHTML` | `<div>` bars, like milon's `getBarcodeHTML()` |

Options: `type`, `width`, `height`, `margin`, `color`, `background`, `text`, `level` (QR), `security` (PDF417). Numbers
and booleans may be given as template literals or strings, and the data may be a number. Invalid data or options fail
the render with the error.

## Validation

`barcode.Valid` is a validation rule for the data a barcode type can encode, including a correct check digit when one is
given:

```go
func (f *StoreProduct) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.EAN, rule.Required, barcode.Valid{Type: barcode.EAN13}),
		rule.Field(&f.SKU, barcode.Valid{Type: barcode.Code39}),
	)
}
```

Like Laravel's own optional rules it accepts an empty value, so add `rule.Required` when the field is mandatory.

## Error handling

The adapter re-exports the core errors: `ErrInvalidData` (matched by every data problem, with `*DataError` for the
details), `ErrInvalidCharacter`, `ErrInvalidLength`, `ErrChecksum`, `ErrUnsupportedType`, `ErrInvalidColor`,
`ErrInvalidOption` and `ErrImageTooLarge`, plus `ErrInvalidConfig` for `Register`. The errors have `Permanent() bool`,
true, so a queued job that renders a barcode is not retried for data that cannot succeed.

```go
svg, err := barcode.From(ctx).For(barcode.EAN13).SVG(code)
if errors.Is(err, barcode.ErrChecksum) { /* ... */ }
```

## Coverage

Compared with the PHP package `milon/barcode` (the full table is in the [core README](../../barcode/README.md#coverage)).
Every type of the package is supported (34 of 34); estimated coverage of the package, including its Laravel integration,
is 85 percent.

| milon/barcode | Status |
| --- | --- |
| `DNS1D`: Code 39 (4 variants), Code 93, Code 128 (A, B, C, auto) | Done. Forced Code 128 sets only validate the data. |
| `DNS1D`: EAN-8, EAN-13, EAN-2, EAN-5, UPC-A, UPC-E, Standard and Interleaved 2 of 5, Codabar | Done. |
| `DNS1D`: MSI, MSI+, Code 11, Pharmacode, two-track Pharmacode, GS1-128 | Done. |
| `DNS1D`: POSTNET, PLANET, RMS4CC, KIX, IMB | Done, drawn with bars of different heights. |
| `DNS2D`: QR Code, Data Matrix, PDF417 | Done. Aztec is an extra. |
| SVG, PNG, base64 PNG and HTML output, size and color arguments | Done. |
| Facade, Blade directives | Replaced by `From(ctx)` and the template functions (done). |
| Config file `config/barcode.php` | Replaced by the `BARCODE_*` environment variables (done). |
| `getBarcodePNGPath`, `setStorPath` | Not done: store the PNG bytes with the `storage` package. |
| Text below the bars in PNG | Not done. SVG prints it. |

## Testing

Tests run the real package through `laraveltest`: configuration from the environment, response headers and bodies on a
route, template functions in a view, and the validation rule. No network is used.

```go
client := laraveltest.New(t,
	laravel.Options{
		Packages: []laravel.Package{barcode.New()},
		Routes:   laravel.Routes{Web: routes},
	},
	laraveltest.Env(map[string]string{"BARCODE_TYPE": "EAN13"}),
)
client.Get("/barcode/svg/400638133393").AssertOK().AssertHeader("Content-Type", "image/svg+xml")
```

## Credit

Barcode encoding by [boombuler/barcode](https://github.com/boombuler/barcode), MIT licensed. This module is not
affiliated with it or with `milon/barcode`.

## License

MIT.
