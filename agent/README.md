# agent

User agent parser for Go: browser, platform, device, device type (desktop, phone, tablet, robot), versions, robots and
accept languages. Standard library only, no framework needed. Part of OzSuite for Go.

Laravel Go counterpart of [jenssegers/agent](https://github.com/jenssegers/agent) by Jens Segers, which builds on
[Mobile Detect](https://github.com/serbanghita/Mobile-Detect) (Serban Ghita and contributors) and
[Crawler Detect](https://github.com/JayBizzle/Crawler-Detect) (Mark Beech). Credit goes to them.

A community package, not an official Laravel package. For Laravel Go (middleware, request helper, template functions)
use the adapter module, see [laravelgo/agent](../laravelgo/agent).

**Laravel Go compatibility:** the adapter module [laravelgo/agent](../laravelgo/agent) requires Laravel Go v0.3.0
since v0.1.1.

## Install

```shell
go get github.com/ozkanozcan/ozsuite-go/agent
```

Requires Go 1.24 or newer.

## Usage

```go
a := agent.FromRequest(r) // or agent.New(userAgent, agent.WithHeaders(r.Header))

a.Browser()          // "Chrome", "Firefox", "Safari", "Edge", "Opera", "IE", ...
a.Version("Chrome")  // "120.0.0.0"
a.Platform()         // "Windows", "OS X", "iOS", "AndroidOS", "Ubuntu", "Linux", "ChromeOS", ...
a.Version(a.Platform())
a.Device()           // "iPhone", "Nexus", "SamsungTablet", "Macintosh", ...
a.DeviceType()       // agent.DeviceDesktop | DevicePhone | DeviceTablet | DeviceRobot | DeviceOther

a.IsMobile(); a.IsTablet(); a.IsPhone(); a.IsDesktop()
a.IsRobot(); a.Robot() // "Googlebot", "Bingbot", ...
a.Languages()          // ["nl-nl", "nl", "en-us", "en"] from Accept-Language, best first

a.Is("Windows")        // PHP is() and magic isWindows(), case-insensitive rule names
ok, err := a.Match(`firefox/1[0-9]+`) // your own regexp against the user agent

info := a.Parse()      // everything above in one JSON friendly struct
```

An `Agent` is immutable and safe for concurrent use. Results are computed on first use and kept. Where PHP has
`setUserAgent` and `setHttpHeaders`, create a new `Agent`.

Headers that change the answer, given with `WithHeaders` or `FromRequest`:

| Header | Effect |
| --- | --- |
| `Accept` with WAP or OBML types, `X-Wap-Profile`, `Profile`, `X-OperaMini-Phone-UA`, `UA-CPU: ARM`, ... | the client is mobile |
| `Accept-Language` | `Languages` |
| `X-Device-User-Agent`, `X-Original-User-Agent`, `X-OperaMini-Phone-UA`, ... | used as the user agent when `User-Agent` is empty |
| `CloudFront-Is-Mobile-Viewer`, `-Tablet-`, `-Desktop-` | decide the device class when the user agent is `Amazon CloudFront` |

## Differences from the PHP package

- The rules are written for Go's RE2 engine, which has no lookahead, so a few rules are expressed differently, and
  the lists are shorter than Mobile Detect's: common phones, tablets, browsers and robots are covered, very rare
  devices may not be. Browser, platform and version answers for common user agents match the PHP package.
- `Is` always uses the extended rule set. PHP's detection type quirk, where calling a magic `isXxx()` changes what
  later `isMobile()` calls check, is not reproduced.
- A user agent is cut at 500 bytes for the device, browser and platform rules (Mobile Detect does the same).
  Robot detection sees the whole value.
- `Device` returns `""` instead of `false` for an unknown device, and like PHP it can answer `"WebKit"` or `"Bot"`
  for clients that match no device.
- Robot names are the matched signature with its first letter upper-cased, as in PHP.

## Coverage of jenssegers/agent

Estimated 80% of the package, including its Laravel integration (see the adapter).

| Feature | Status |
| --- | --- |
| `browser`, `platform`, `device`, `version` | done (rule lists reimplemented, shorter than the PHP data) |
| `isDesktop`, `isPhone`, `isMobile`, `isTablet`, `deviceType` | done |
| `isRobot`, `robot` | done (own robot list in the style of Crawler Detect) |
| `languages` | done |
| `is()` and the magic `isXxx()` methods | done as `Is(name)` |
| `match()` | done as `Match` (RE2 syntax) |
| `setUserAgent`, `setHttpHeaders` | not applicable, create a new `Agent` |
| Mobile Detect header checks and CloudFront headers | done |
| `version` as a float | done as `VersionFloat` |
| Mobile Detect `mobileGrade` and other removed or deprecated methods | not done |
| Static rule getters (`getBrowsers`, `getOperatingSystems`, ...) | not done |
| Service provider, facade | adapter module |

## Testing

```shell
go test ./...
```

The tests use the vectors of jenssegers/agent's own test suite and need no network.

## Support and custom work

This package is built and maintained by [Özkan Özcan](https://ozkanozcan.com). See it running in the
[live demo](https://godemo.ozkanozcan.com).

Need a fix sooner, a custom feature, a port of another Laravel package, or a project moved to Laravel Go?
[Hire me](https://ozkanozcan.com/laravel-rust/?utm_source=github&utm_medium=readme&utm_campaign=ozsuite-go-agent): I reply within one working day.

## License

MIT. See [LICENSE](LICENSE) and [NOTICE](NOTICE).
