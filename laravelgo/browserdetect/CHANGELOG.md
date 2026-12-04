# Changelog

## v0.1.0

- Laravel Go package: reads `BROWSER_DETECT_CACHE`, `BROWSER_DETECT_CACHE_INTERVAL`, `BROWSER_DETECT_CACHE_MAX_ENTRIES`
  and `BROWSER_DETECT_MAX_HEADER_LENGTH`, builds the parser and registers it as a service (`From(ctx)`).
- `Detect(r)` returns the detection of a request; a web middleware detects once per request.
- Template functions `browser`, `deviceType`, `isMobile`, `isTablet`, `isDesktop`, `isBot`, the vendor and platform flags,
  `isInApp` and `isIEVersion`: the counterparts of the Blade directives.
- `browser-detect:parse --agent="..."` command.
