# Changelog

## v0.1.0

Unreleased. Initial release.

- `New`, `FromRequest` and `FromHeaders` create an `Agent` from a user agent string, an `*http.Request` or a header
  set. Alternative user agent headers (`X-Device-User-Agent`, `X-OperaMini-Phone-UA`, ...) are used when
  `User-Agent` is empty. The detection rules look at the first 500 bytes.
- `Browser`, `Platform`, `Device`, `Version`, `VersionFloat`, `Is`, `Match`, `Languages` and `ParseAcceptLanguage`.
- `IsMobile`, `IsTablet`, `IsPhone`, `IsDesktop`, `IsRobot`, `Robot` and `DeviceType` (`DeviceDesktop`, `DevicePhone`,
  `DeviceTablet`, `DeviceRobot`, `DeviceOther`).
- Mobile gateway and `Accept` header checks, and the Amazon CloudFront viewer headers.
- `Parse` returns an `Info` snapshot with JSON tags.
- Rule tables for phones, tablets, operating systems, browsers and robots, written for RE2.
