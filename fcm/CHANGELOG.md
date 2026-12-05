# Changelog

## v0.1.0 - Initial release

- `fcm.New(Config, ...Option)` client for the FCM HTTP v1 API (`POST /v1/projects/{project}/messages:send`) with service account authentication: RS256 JWT bearer grant, scope `https://www.googleapis.com/auth/firebase.messaging`, access token cached until 60 seconds before it expires.
- `Client.Send`, `Client.Validate` (`validate_only`), `Client.SendTo` and `Client.SendMulticast` (one request per token, bounded concurrency, per-token `MulticastReport` with `ValidTokens` and `InvalidTokens`).
- `Message` (`Name`, `Token`, `Topic`, `Condition`, `Data`, `Notification`, `Android`, `APNS`, `Webpush`, `FCMOptions`, `Custom`, `Project`), JSON round-trippable, with `Validate`.
- `*APIError` mapping the FCM error codes (`UNREGISTERED`, `INVALID_ARGUMENT`, `QUOTA_EXCEEDED`, `UNAVAILABLE`, ...) with category sentinels, `IsInvalidToken`, `Retryable`, `Permanent` and `RetryAfter`; `*AuthError` for the token endpoint.
- Standard library only.
