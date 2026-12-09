# browserdetect

Browser, platform, rendering engine and device detection from the `User-Agent`: is it a phone, a tablet, a desktop, a
bot or an app's web view? Part of OzSuite for Go.

Laravel Go counterpart of [`hisorange/browser-detect`](https://github.com/hisorange/browser-detect) by Zsolt Varga (and
of the Rust crate `laravel-browser-detect`). A community package, not an official Laravel package. This is the
framework-independent core; for Laravel Go use [laravelgo/browserdetect](../laravelgo/browserdetect).

**Laravel Go compatibility:** the adapter module [laravelgo/browserdetect](../laravelgo/browserdetect) requires Laravel Go v0.3.0
since v0.1.1.

## Install

```shell
go get github.com/ozkanozcan/ozsuite-go/browserdetect
```

## Usage

```go
parser, err := browserdetect.New()
if err != nil {
	return err
}

d := parser.Parse(r.UserAgent())

switch {
case d.IsBot:
	// Crawlers are identified too.
case d.IsMobile:
	// Send the mobile version.
}

fmt.Println(d.BrowserName, d.PlatformName, d.BrowserEngine, d.DeviceType()) // Chrome 120 Windows 10 Blink Desktop
```

`browserdetect.Parse(agent)` uses a shared parser with the default settings. A `Detection` is shared by every caller
that parsed the same User-Agent, so treat it as read-only. It marshals to JSON with the PHP keys (`isMobile`,
`browserVersionMajor`, ...), and `ToMap()` and `Get("isBot")` (or `Get("is_bot")`) read values by key.

| PHP call | Go |
| --- | --- |
| `isMobile()`, `isTablet()`, `isDesktop()`, `isBot()`, `isInApp()` | fields `IsMobile`, `IsTablet`, `IsDesktop`, `IsBot`, `IsInApp` |
| `isChrome()`, `isFirefox()`, `isOpera()`, `isSafari()`, `isEdge()`, `isIE()` | fields `IsChrome` ... `IsIE` |
| `isWindows()`, `isLinux()`, `isMac()`, `isAndroid()` | fields `IsWindows` ... `IsAndroid` |
| `browserName()`, `browserFamily()`, `browserVersion()`, `browserEngine()` | `BrowserName`, `BrowserFamily`, `BrowserVersion`, `BrowserEngine` |
| `browserVersionMajor()` / `Minor()` / `Patch()` | `BrowserVersionMajor` / `Minor` / `Patch` |
| `platformName()`, `platformFamily()`, `platformVersion()` and the three pieces | `PlatformName` ... |
| `deviceFamily()`, `deviceModel()`, `userAgent()` | `DeviceFamily`, `DeviceModel`, `UserAgent` |
| `deviceType()` | `DeviceType()` |
| `isIEVersion($v, $op)` | `IsIEVersion(v, op)` |
| `toArray()` | `ToMap()` or `json.Marshal` |

Values the parser cannot find keep the PHP defaults (`"Unknown"` families, `0` versions); `BrowserName` and
`PlatformName` are empty for an unknown family, as in the PHP package. Names follow the `uap-core` database (`Mac OS X`,
`Mobile Safari`, `IE`), where the PHP package uses Matomo's names, so a few family strings differ from the original.

## Configuration

```go
parser, _ := browserdetect.New(
	browserdetect.WithCacheInterval(24*time.Hour), // cache.interval, 10080 seconds by default
	browserdetect.WithMaxHeaderLength(1024),       // security.max-header-length, 2048 by default
	browserdetect.WithCacheMaxEntries(5000),       // the PHP cache is unbounded, this one is not
	browserdetect.WithCache(true),
)
```

## Coverage of `hisorange/browser-detect`

| Feature | Status |
| --- | --- |
| Result API (device class, vendors, platforms, versions, engine, device, in-app, IE version, device type) | Done |
| `toArray()` and `jsonSerialize()` | Done (`ToMap`, JSON tags) |
| Standalone parser, `parse($agent)`, `config()` | Done |
| Result cache with interval and a runtime cache | Done in memory |
| `security.max-header-length` | Done |
| Bot detection and the Prerender rule | Done |
| In-app detection | Done |
| `cache.prefix` and persisting results in the application cache | Not done: parsing takes microseconds, a shared cache costs more than it saves |
| Reading `$_SERVER['HTTP_USER_AGENT']` in standalone mode | Not applicable in Go |
| Pipeline contracts (`StageInterface`, `Payload`) | Not applicable: internal in PHP |
| Matomo `device-detector` names | Replaced by the `uap-core` database |

About 90 percent of the PHP package's features are covered (the Laravel integration is in the adapter module).

## Credits and data

Original package: `hisorange/browser-detect`, MIT, by Zsolt Varga. No code was copied. Names come from the
[`ua-parser/uap-core`](https://github.com/ua-parser/uap-core) regex database (Apache-2.0, bundled unmodified in `data/`)
applied with [`uap-go`](https://github.com/ua-parser/uap-go) (Apache-2.0, which depends on `hashicorp/golang-lru`, MPL-2.0).
Bots come from [`crawler-user-agents`](https://github.com/monperrus/crawler-user-agents) (MIT). See [NOTICE](NOTICE).

## Support and custom work

This package is built and maintained by [Özkan Özcan](https://ozkanozcan.com). See it running in the
[live demo](https://godemo.ozkanozcan.com).

Need a fix sooner, a custom feature, a port of another Laravel package, or a project moved to Laravel Go?
[Hire me](https://ozkanozcan.com/laravel-rust/?utm_source=github&utm_medium=readme&utm_campaign=ozsuite-go-browserdetect): I reply within one working day.

## License

MIT. See [LICENSE](LICENSE) and [NOTICE](NOTICE).
