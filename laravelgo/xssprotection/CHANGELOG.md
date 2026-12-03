# Changelog

## v0.1.0

- `Package` with `New(configure ...func(*Config))` and `Register`: reads the `XSS_PROTECTION_*` settings, applies the
  configure functions, builds the `Protector`, registers the service. A bad setting stops the application from starting.
- `CleanInput` middleware: cleans query and body input (JSON, forms, any depth) through the request's `Transform`,
  without reading the body early unless terminate or event is on. `Except` keys per middleware.
- Settings: file uploads, Blade echoes, completely replace, terminate (403), dispatch event, profile, evil tags and
  attributes, skip keys, skip paths, skip routes, global registration. `Config.SkipWhen` and `Config.SkipKeyWhen`
  callbacks, `Config.BladeEchoTags`.
- `MaliciousInputFound` event with the sorted keys, their original values and the request; dispatched before a request is
  terminated.
- Disallowed file uploads are found by reading the start of a multipart body and answered with 403.
- `From`, `Clean` and `CleanMap` helpers, and re-exports of the core types.
