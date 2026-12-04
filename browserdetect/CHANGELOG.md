# Changelog

## v0.1.0

- `Parser` with `New(options...)`, `Parse(agent)` and a standalone `Parse(agent)` function, the counterpart of
  `hisorange/browser-detect`'s `Parser`.
- `Detection` result with the PHP keys as JSON tags: browser family, name, version and pieces, engine, platform family,
  name, version and pieces, device brand and model, `IsMobile`, `IsTablet`, `IsDesktop`, `IsBot`, `IsInApp`, the vendor
  flags (`IsChrome`, `IsFirefox`, `IsOpera`, `IsSafari`, `IsEdge`, `IsIE`), the platform flags (`IsWindows`, `IsLinux`,
  `IsMac`, `IsAndroid`), `IsIEVersion`, `DeviceType`, `ToMap` and `Get(key)`.
- Names and versions from the bundled `uap-core` regex database, bots from the `crawler-user-agents` list, and rules for
  phones, tablets, engines and in-app browsers. Prerender is a bot; exactly one of mobile, tablet and desktop is true.
- In-memory result cache with an interval, a capacity limit and an off switch, and the User-Agent length limit.
- `testdata/vectors.json`, shared with the Rust crate `laravel-browser-detect`.
