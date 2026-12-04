# Changelog

## v0.1.0 - Initial release

- `Package` with `New(configure ...func(*Config))` and an idempotent `Register`: reads the `AVATAR_*` settings from the
  environment, builds the template avatar, registers the package service. An invalid setting stops the application
  from starting.
- `From(ctx)` returns the template avatar and `Make(ctx, name)` an avatar for a name (the `Avatar::create` of the PHP
  facade). Avatars are immutable values.
- `Base64(ctx, avatar)` caches the PNG data URI in the framework's default cache.
- View functions `avatar` (inline SVG as safe markup), `avatarURI` (SVG data URI), `avatarBase64` (PNG data URI) and
  `avatarGravatar`, with per-call key and value options.
- `SVGResponse` and `PNGResponse` with `Cache-Control` from the cache settings.
- Re-exports of the core module's types, so applications import one package.
