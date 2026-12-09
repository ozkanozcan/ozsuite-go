# Changelog

## v0.1.0 - Initial release

- `webpush.New(Config, ...Option)` client that sends Web Push messages (RFC 8030) with VAPID (RFC 8292, ES256 JWT, `Authorization: vapid t=..., k=...`, header reused per origin) and `aes128gcm` payload encryption (RFC 8291, RFC 8188), checked against the RFC 8291 example.
- `Client.Send`, `Client.SendMessage` and `Client.SendMany` (bounded concurrency, a `Report` per subscription with `Success` and `Expired`); `TTL`, `Urgency`, `Topic` and `Content-Type` headers.
- VAPID keys: `GenerateVAPIDKeys`, `LoadVAPIDKeys` (base64url, padded, unpadded or standard), `ParseVAPIDKeysPEM` and `LoadVAPIDKeysFile` (SEC1 and PKCS#8).
- `Subscription` and `ParseSubscription` for the browser's `PushSubscription.toJSON()`.
- `Message` and `DeclarativeMessage` with the methods and JSON shapes of the PHP `WebPushMessage` and `DeclarativeWebPushMessage`; JSON round-trippable, with `Validate`.
- Automatic padding like the PHP package (`PadCompat`, `NoPadding`, `PadTo`, `ParsePadding`).
- `*APIError` with `Expired`, `Permanent` and `RetryAfter`, `ErrExpired`, and permanent local sentinels. Subscriptions stored with the legacy `aesgcm` coding are accepted and sent as `aes128gcm`; unknown codings return `ErrUnsupportedEncoding`.
- Standard library only.
