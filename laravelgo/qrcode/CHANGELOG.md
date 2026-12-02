# Changelog

## v0.1.0 - Initial release

- `Package` with `New(configure ...func(*Config))` and an idempotent `Register`: reads the `QRCODE_*` settings from
  the environment, builds the default builder, registers the package service. An invalid setting stops the application
  from starting.
- `From(ctx)` returns an immutable builder that starts from the configured defaults.
- View functions `qrcode` (inline SVG as safe markup) and `qrcodeURI` (`data:` URI for an `<img src>`, SVG or PNG), with
  per-call options `size`, `margin`, `ec`, `color`, `background`, `style`, `encoding` and `format`.
- Response helpers `SVGResponse`, `PNGResponse` and `Response` with the matching `Content-Type`.
- Re-exports of the core module's builder, option types, payload helpers (`Email`, `Phone`, `SMS`, `Geo`, `Bitcoin`,
  `WiFi`, `VCard`, `URL`) and error sentinels.
