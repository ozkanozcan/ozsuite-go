# laravelgo/browserdetect

Browser, platform, engine and device detection for Laravel Go. Part of OzSuite for Go.

Laravel Go counterpart of [`hisorange/browser-detect`](https://github.com/hisorange/browser-detect) by Zsolt Varga (and
of the Rust crate `laravel-browser-detect`). A community package, not an official Laravel package. It is a thin adapter
over the core module [browserdetect](../../browserdetect).

## Install

```shell
go get github.com/ozkanozcan/ozsuite-go/laravelgo/browserdetect
```

In `bootstrap/app.go`:

```go
Packages: []laravel.Package{browserdetect.New()},
```

The package registers the parser as a service (`browserdetect.From(ctx)`), a web middleware that detects the browser
once per request, the template functions and the `browser-detect:parse` command.

## In a handler

```go
func show(r *web.Request) *web.Response {
	d := browserdetect.Detect(r) // the Browser facade of the PHP package

	if d.IsBot {
		return web.Text("Hello, crawler")
	}

	return web.Text(d.BrowserName + " on " + d.PlatformName)
}
```

`Detect` returns the request's `*Detection` (see the core module for every field). A request without a `User-Agent` is
an unknown desktop. To parse another User-Agent, call `browserdetect.From(r).Parse(agent)`.

## In a template

The counterparts of the Blade directives `@mobile`, `@tablet`, `@desktop` and `@browser('isBot')`:

```html
{{if isMobile}}<p>This is the MOBILE template!</p>
{{else if isTablet}}<p>This is the TABLET template!</p>
{{else}}<p>This is the DESKTOP template!</p>{{end}}

{{if browser "isBot"}}<p>Bots are identified too :)</p>{{end}}
<p>{{(browser).BrowserName}} on {{browser "platformName"}}</p>
{{if isIEVersion 9 "<="}}<p>Please update your browser.</p>{{end}}
```

| Function | Answer |
| --- | --- |
| `browser` | The whole `*Detection`. |
| `browser key` | One value by PHP key or `snake_case`. An unknown key fails the render. |
| `isMobile`, `isTablet`, `isDesktop`, `isBot`, `isInApp` | Device class and flags. |
| `isChrome`, `isFirefox`, `isOpera`, `isSafari`, `isEdge`, `isIE` | Browser vendor. |
| `isWindows`, `isLinux`, `isMac`, `isAndroid` | Operating system. |
| `isIEVersion version [operator]` | Compare the Internet Explorer version (default `=`). |
| `deviceType` | `Mobile`, `Tablet`, `Bot`, `Desktop` or `Unknown`. |

A view function receives only a context, so the web middleware detects the browser first. Pages outside the web
middleware group answer "no" to every question.

## Configuration

| Variable | PHP key | Default | Meaning |
| --- | --- | --- | --- |
| `BROWSER_DETECT_CACHE` | | `true` | Keep parsed results in memory. |
| `BROWSER_DETECT_CACHE_INTERVAL` | `cache.interval` | `10080` | Seconds a result stays cached. |
| `BROWSER_DETECT_CACHE_MAX_ENTRIES` | | `10000` | Cache capacity. |
| `BROWSER_DETECT_MAX_HEADER_LENGTH` | `security.max-header-length` | `2048` | Byte length where the User-Agent is cut off. |

`browserdetect.New(func(c *browserdetect.Config) { c.MaxHeaderLength = 1024 })` changes settings in code. The PHP key
`cache.prefix` has no counterpart: the cache lives in the process.

## Command

```shell
go run . browser-detect:parse --agent="Mozilla/5.0 (Linux; Android 11; Pixel 5) AppleWebKit/537.36 Chrome/120.0.0.0 Mobile Safari/537.36"
```

## Coverage of `hisorange/browser-detect`

| Feature | Status |
| --- | --- |
| Result API, standalone parser, cache, header limit, bots, in-app | Done (core module) |
| Service provider and config | Done (`BROWSER_DETECT_*`) |
| Facade (`Browser::isMobile()`) | Done as `Detect(r)` and `From(ctx)` |
| Blade directives `@mobile`, `@tablet`, `@desktop`, `@browser(..)` | Done as template functions |
| Publishing `config/browser-detect.php` | Not applicable: settings come from the environment |
| Persisting results in the application cache, `cache.prefix` | Not done (see the core README) |

About 90 percent of the PHP package's features are covered.

## License

MIT. See [LICENSE](LICENSE) and [NOTICE](NOTICE).
