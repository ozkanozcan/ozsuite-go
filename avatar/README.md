# avatar

Initials avatars for Go: turn a name or an email address into a PNG, an SVG or a Gravatar URL. Part of OzSuite for Go.
The framework-independent core of [laravelgo/avatar](../laravelgo/avatar) and the Go counterpart of the PHP package
[`laravolt/avatar`](https://github.com/laravolt/avatar) (created by Bayu Hendra Winata and the Laravolt contributors,
MIT licensed) and of the `laravel-initials-avatar` Rust crate, with the same config keys, themes and color picking.

A community package, not an official Laravel package.

**Laravel Go compatibility:** the adapter module [laravelgo/avatar](../laravelgo/avatar) requires Laravel Go v0.3.0
since v0.1.1.

## Install

```shell
go get github.com/ozkanozcan/ozsuite-go/avatar
```

## Usage

```go
a := avatar.New(avatar.DefaultConfig()).Create("Joko Widodo")

a.Initials()                 // "JW"
a.SVG()                      // <svg ...>
uri, err := a.Base64()       // data:image/png;base64,...
a.Gravatar()                 // https://www.gravatar.com/avatar/<sha256>?s=100
_, err = a.Save("joko.png")  // .jpg works too

square := a.WithShape(avatar.Square).WithBorder(2, avatar.BorderForeground, 12).WithUppercase(true)
```

An `Avatar` is an immutable value: every `With` method returns a copy. `Create` picks the theme, colors and font
from the name (the sum of its bytes modulo the number of choices, the rule of the PHP package), so a user always gets
the same avatar. Call the `With` methods after `Create`.

| PHP | Go |
| --- | --- |
| `Avatar::create($name)` | `a.Create(name)` |
| `->toBase64()` | `.Base64()` |
| `->toSvg()` | `.SVG()` |
| `->toGravatar($params)` | `.Gravatar()` or `.GravatarWith(map[string]string{"d": "identicon"})` |
| `->save($path, $quality)` | `.Save(path)` or `.SaveQuality(path, quality)` |
| `->getInitial()` | `.Initials()` |
| `->getImageObject()` | `.Render()` (an `*image.NRGBA`) |
| `->setTheme('pastel')` | `.WithTheme("pastel")` |
| `->setDimension(w, h)` | `.WithDimension(w, h)` |
| `->setBorder(size, color, radius)` | `.WithBorder(size, color, radius)` |
| `exportImage`, `exportResponsiveSizes`, `bulkExport`, `exportSpriteSheet` | `Export`, `ExportResponsiveSizes`, `BulkExport`, `ExportSpriteSheet` |
| `->setGenerator($g)` | `.WithGenerator(g)` with the `Generator` interface |

PNG output is drawn without a graphics library, with the bundled Open Sans Bold subset (Latin, Latin Extended, Greek,
Cyrillic; SIL OFL 1.1). For other scripts such as Arabic or CJK pass a font with the glyphs:
`WithFont(avatar.FontFile("Scheherazade-Regular.ttf"))` or `avatar.FontData(bytes)`. Glyphs are placed one by one without
shaping, as the PHP package does with GD. `ASCII` transliterates Latin, Cyrillic and Greek; other scripts vanish.

## Dependencies

[`golang.org/x/image`](https://pkg.go.dev/golang.org/x/image) (BSD-3-Clause) reads the font and rasterizes glyphs;
[`golang.org/x/text`](https://pkg.go.dev/golang.org/x/text) (BSD-3-Clause) decomposes accents for ASCII
transliteration. Everything else is the standard library.

## Coverage of the PHP package

Estimated coverage of `laravolt/avatar` 7.x: **about 78%** (the Rust crate also does lossless WebP, so it is about 80%).
Not applicable items are left out of the count.

| Feature | Status |
| --- | --- |
| `create`, `toBase64` with cache, `toSvg`, `toGravatar`, `save`, `getInitial` | done |
| Shapes `circle` and `square`, width, height, responsive SVG | done |
| Chars, font size, uppercase, ascii, rtl, border size, color and radius | done |
| Backgrounds and foregrounds picked from the name | done |
| Fonts list, `setFont`, `setFontFamily` | done (one bundled font instead of two) |
| Themes: named, `*`, `addTheme`, `setTheme` | done |
| Custom initials generator | done (`Generator` interface) |
| Cache `enabled`, `key_prefix`, `duration` | done |
| Config file | done as `AVATAR_*` variables; themes in code |
| Service provider and facade | done (adapter: `Package`, `Make`, `From`) |
| HTTP response of an image | done (adapter: `PNGResponse`, `SVGResponse`) |
| `getImageObject` | partial: `Render` returns an `*image.NRGBA`, not an Intervention object |
| `exportImage` png and jpg, `exportResponsiveSizes`, `bulkExport` | done |
| `exportImage` webp | not done: the standard library has no WebP encoder |
| `exportSpriteSheet`, `toPlaceholder` | done |
| Config `generator` class name | partial: set the generator in code |
| `exportWithWatermark`, export stats and options getters | not done |
| HD config sections, storage optimization (`storeOptimized`, cleanup, quotas), `HDAvatar` API payloads | not done |
| `driver` (`gd` or `imagick`), Lumen provider | not applicable |

Differences on purpose: the bundled font is Open Sans Bold (OFL) and the PHP package's second font is not bundled.
Initials ignore extra whitespace (`"A  B"` is `AB`). `uppercase` uses Unicode rules. Gravatar query values are
URL-escaped. A circle on a non-square canvas is centered in the height too.

## Testing

```shell
go test ./...
```

Tests decode the generated PNGs and check shapes, borders, text placement and caching. No external service is used.

## Support and custom work

This package is built and maintained by [Özkan Özcan](https://ozkanozcan.com). See it running in the
[live demo](https://godemo.ozkanozcan.com).

Need a fix sooner, a custom feature, a port of another Laravel package, or a project moved to Laravel Go?
[Hire me](https://ozkanozcan.com/laravel-rust/?utm_source=github&utm_medium=readme&utm_campaign=ozsuite-go-avatar): I reply within one working day.

## License

MIT. See [LICENSE](LICENSE). The API mirrors `laravolt/avatar` (MIT, Copyright (c) 2016 Laravolt); its notice and the
Open Sans font license are in [NOTICE](NOTICE) and [fonts/OFL.txt](fonts/OFL.txt).
