# Changelog

## v0.1.0 - Initial release

- `Builder`, an immutable fluent builder in the style of the PHP package `simplesoftwareio/simple-qrcode`:
  size, margin, error correction (L, M, Q, H), foreground and background color (with alpha), module style
  (square or dot), text encoding (UTF-8, ISO-8859-1, ASCII), output format and a forced QR version.
- SVG output (document and inline element) and PNG output written with the standard library; `data:` URIs,
  `Generate` and `Write`.
- Logo merge into PNG output (PNG, JPEG or GIF logo), with error correction `H` selected automatically.
- `Matrix` for the encoded modules (width, version, per-module access).
- Payload helpers: `URL`, `Email`, `Phone`, `SMS`, `Geo`, `Bitcoin`, `WiFi` and `VCard`.
- Sentinel errors for `errors.Is` and a typed `*SizeError`.
- Matrix computed by `github.com/yeqown/go-qrcode/v2` v2.3.0 (root module only).
