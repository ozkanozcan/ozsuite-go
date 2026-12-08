# laravelgo/avatar

Initials avatars for [Laravel Go](https://laravel.com/go): turn a name or an email address into a PNG, an SVG or a
Gravatar URL, configured from `.env`, reachable from any context, usable in views and as HTTP responses. A thin adapter
over the framework-independent [avatar](../../avatar) core module. Part of OzSuite for Go. It is the Laravel Go
counterpart of the PHP package [`laravolt/avatar`](https://github.com/laravolt/avatar) (created by Bayu Hendra Winata
and the Laravolt contributors, MIT licensed) and of the `laravel-initials-avatar` Rust crate.

This is a community package, not an official Laravel package. Laravel Go is pre-1.0, so its API may change; all framework
code lives in this module, the core does not depend on it.

## Install

```shell
go get github.com/ozkanozcan/ozsuite-go/laravelgo/avatar
```

Requires Go 1.27 and Laravel Go v0.1.0 or newer; tested with v0.3.0. List the package in `bootstrap/app.go`:

```go
import (
	laravel "go.laravel.com"

	"github.com/ozkanozcan/ozsuite-go/laravelgo/avatar"
)

func Options() laravel.Options {
	return laravel.Options{
		Packages: []laravel.Package{avatar.New()},
	}
}
```

`avatar.New` accepts functions that change the settings after they are read from the environment, which is also where
custom themes go:

```go
avatar.New(func(cfg *avatar.Config) {
	cfg.Themes = append(cfg.Themes, avatar.NamedTheme{
		Name:  "brand",
		Theme: avatar.Palette([]string{"#0f766e", "#1d4ed8"}, []string{"#ffffff"}),
	})
	cfg.Theme = []string{"brand"}
})
```

## Configuration

Every setting is optional (see [.env.example](.env.example)). `Register` returns an error, so the application refuses to
start, when a value is invalid.

| Variable | Default | Meaning |
| --- | --- | --- |
| `AVATAR_SHAPE` | `circle` | `circle` or `square`. |
| `AVATAR_WIDTH` / `AVATAR_HEIGHT` | `100` | Pixels. |
| `AVATAR_RESPONSIVE` | `false` | Leave `width` and `height` off the SVG. |
| `AVATAR_CHARS` | `2` | Number of initials. A one word name uses its first N characters. |
| `AVATAR_FONT_SIZE` | `48` | Pixels. |
| `AVATAR_UPPERCASE` | `false` | Uppercase the initials. |
| `AVATAR_ASCII` | `false` | Transliterate the name to ASCII first. |
| `AVATAR_RTL` | `false` | Reverse the initials for right-to-left scripts. |
| `AVATAR_FONTS` | bundled font | Comma-separated font files for PNG. One is picked from the name. |
| `AVATAR_FOREGROUNDS` | `#FFFFFF` | Comma-separated text colors. |
| `AVATAR_BACKGROUNDS` | 15 Material colors | Comma-separated fill colors. |
| `AVATAR_BORDER_SIZE` | `1` | Pixels. |
| `AVATAR_BORDER_COLOR` | `background` | `foreground`, `background` or a color. |
| `AVATAR_BORDER_RADIUS` | `0` | Corner radius of square avatars. |
| `AVATAR_THEME` | `colorful` | Comma-separated theme names, or `*` for all. |
| `AVATAR_CACHE_ENABLED` | `true` | Cache `Base64` output. |
| `AVATAR_CACHE_PREFIX` | `avatar_` | Cache key prefix. |
| `AVATAR_CACHE_DURATION` | `86400` | Seconds. `0` disables caching. |
| `AVATAR_CACHE_FOREVER` | `false` | Cache without expiry. |

The variable names match the Rust crate.

## Usage

```go
func Show(r *web.Request) *web.Response {
	return avatar.PNGResponse(avatar.Make(r, r.PathValue("name")).WithSize(64))
}

svg := avatar.Make(ctx, "Joko Widodo").WithShape(avatar.Square).SVG()
uri, err := avatar.Base64(ctx, avatar.Make(ctx, "Joko Widodo")) // through the framework cache
```

`PNGResponse` sends `image/png` and `SVGResponse` `image/svg+xml`, both with a `Cache-Control` header from the cache
settings. A failure becomes the error response `web.Fail` produces. `avatar.Base64` shares the PNG data URI across
processes (Redis, the database cache); the core `Avatar.Base64` caches in memory.

In a view:

```html
{{avatar .Name "size" 48 "shape" "square"}}
<img src="{{avatarURI .Name "theme" "pastel"}}" alt="">
<img src="{{avatarBase64 .Name "size" 64}}" alt="">
<img src="{{avatarGravatar .Email "size" 80 "d" "identicon"}}" alt="">
```

`avatar` inlines the `<svg>` as safe markup, `avatarURI` returns an SVG data URI, `avatarBase64` a PNG data URI,
`avatarGravatar` a Gravatar URL (other options such as `d` and `r` become query parameters). Options for the first
three: `size`, `width`, `height`, `shape`, `chars`, `fontSize`, `theme`, `background`, `foreground`, `borderSize`,
`borderColor`, `borderRadius`, `uppercase`, `ascii`, `rtl`, `responsive`, `fontFamily`. A bad option fails the render.

The full builder API (`With` methods, `Save`, `Export`, `BulkExport`, ...) is documented in the
[core module](../../avatar).

## Coverage of the PHP package

Estimated coverage of `laravolt/avatar` 7.x including its Laravel integration: **about 78%**. Not applicable items are
left out of the count.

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

## Testing

```shell
go test ./...
```

The tests boot an application with `laraveltest`, check the settings, views, responses and the framework cache. No
external service is used.

## License

MIT. See [LICENSE](LICENSE). The API mirrors `laravolt/avatar` (MIT, Copyright (c) 2016 Laravolt); its notice and the
Open Sans font license are in [NOTICE](NOTICE).
