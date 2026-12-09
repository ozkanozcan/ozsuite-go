# fcm

[Firebase Cloud Messaging](https://firebase.google.com/docs/cloud-messaging) (FCM HTTP v1) client for Go: push messages
to device tokens, topics and conditions, multicast with per-token results, and service account authentication. Standard
library only, no framework needed. Part of OzSuite for Go. It is the Go counterpart of the `laravel-fcm` Rust crate and
of the PHP package [`laravel-notification-channels/fcm`](https://github.com/laravel-notification-channels/fcm).

For Laravel Go notifications use the adapter module, see [laravelgo/fcm](../laravelgo/fcm).
This is a community package, not an official Laravel package.

**Laravel Go compatibility:** the adapter module [laravelgo/fcm](../laravelgo/fcm) requires Laravel Go v0.3.0
since v0.1.1.

## Install

```shell
go get github.com/ozkanozcan/ozsuite-go/fcm
```

Requires Go 1.24 or newer.

## Usage

```go
client, err := fcm.New(fcm.Config{CredentialsFile: "service-account.json"})
if err != nil {
	return err // wraps fcm.ErrInvalidConfig or fcm.ErrInvalidCredentials
}

message := fcm.NewMessage().
	WithNotification("Account Activated", "Your account has been activated.").
	WithImage("https://example.com/url-to-image-here.png").
	WithData(map[string]string{"data1": "value", "data2": "value2"}).
	WithAndroid(map[string]any{"notification": map[string]any{"color": "#0A0A0A", "sound": "default"}}).
	WithAPNS(map[string]any{"payload": map[string]any{"aps": map[string]any{"sound": "default"}}})

// One device
name, err := client.Send(ctx, message.WithToken(deviceToken))

// A topic or a condition
client.Send(ctx, message.WithTopic("news"))
client.Send(ctx, message.WithCondition("'dogs' in topics || 'cats' in topics"))

// Ask FCM to check the message without delivering it (validate_only)
err = client.Validate(ctx, message.WithToken(deviceToken))

// Several devices: one request per token, per-token results, a failing token never stops the others
report, err := client.SendMulticast(ctx, message, tokens)
for _, token := range report.InvalidTokens() {
	// delete it from your database
}
```

`Message` has the fields `Name`, `Token`, `Topic`, `Condition`, `Data` (string map), `Notification` (`Title`, `Body`,
`Image`), the free-form sections `Android`, `APNS`, `Webpush` and `FCMOptions`, `Custom` (any other top-level section,
merged last) and `Project` (a named project, used by the adapter). Unset and empty fields are left out of the request,
as in the PHP package. A `Message` round-trips through JSON, so it can be queued.

### Authentication

`New` reads a Google service account key from `Config.CredentialsFile` or `Config.CredentialsJSON` (which wins). The
client signs a JWT with the key (RS256, scope `https://www.googleapis.com/auth/firebase.messaging`), exchanges it at the
key's `token_uri` for an access token and caches the token until 60 seconds before it expires. Concurrent sends share
one exchange. `Config.ProjectID` overrides the `project_id` of the key. `Config.String()` and `%#v` redact the key.

### Reports and errors

`SendMulticast` returns a `MulticastReport`, a slice of `SendReport` (`Target`, `Name`, `Err`) in token order, with
`Successes`, `Failures`, `HasFailures`, `ValidTokens` and `InvalidTokens`. Empty tokens are skipped. At most
`Config.MaxConcurrency` requests (default 20) run at the same time. FCM has no batch endpoint, so there is one request
per token. Only a failure to get an access token makes `SendMulticast` return an error.

FCM refusals are `*fcm.APIError` (`Status`, `Code`, `Message`, `GoogleStatus`, `Fields`, `RetryAfter`). Match them with
`errors.As`, with a category sentinel such as `errors.Is(err, fcm.ErrUnregistered)`, or with a code:
`errors.Is(err, &fcm.APIError{Code: fcm.CodeQuotaExceeded})`. The codes are `UNREGISTERED`, `INVALID_ARGUMENT`,
`QUOTA_EXCEEDED`, `UNAVAILABLE`, `INTERNAL`, `SENDER_ID_MISMATCH`, `THIRD_PARTY_AUTH_ERROR`,
`THIRD_PARTY_PERMISSION_DENIED` and `UNSPECIFIED_ERROR`.

- `IsInvalidToken()` is true for `UNREGISTERED`, and for `INVALID_ARGUMENT` when FCM blames `message.token`. A bad
  payload is also `INVALID_ARGUMENT`, but does not mean the token is dead.
- `Retryable()` is true for `UNAVAILABLE`, `INTERNAL` and `QUOTA_EXCEEDED`; `RetryAfter` is the `Retry-After` header.
- `Permanent()` tells a queue not to retry (HTTP 4xx except 408 and 429).

A refused service account assertion is `*fcm.AuthError` (for example `invalid_grant`). Local problems wrap the sentinels
`ErrInvalidConfig`, `ErrMissingCredentials`, `ErrInvalidCredentials`, `ErrMissingTarget` and `ErrEmptyMessage`.

## Testing

The test suite uses `httptest` fake servers for the token endpoint and FCM, and a throwaway RSA key generated in the
test. It never calls Google. Use `WithBaseURL(server.URL)` and `WithTokenURL(server.URL + "/token")` to point your own
tests at a fake server.

## Not covered

The client does not retry on its own (use `Permanent` and `Retryable`), and does not implement topic subscription
management (`iid` API), the batch endpoint or the legacy HTTP API. Not verified against a live Firebase project.

## Support and custom work

This package is built and maintained by [Özkan Özcan](https://ozkanozcan.com). See it running in the
[live demo](https://godemo.ozkanozcan.com).

Need a fix sooner, a custom feature, a port of another Laravel package, or a project moved to Laravel Go?
[Hire me](https://ozkanozcan.com/laravel-rust/?utm_source=github&utm_medium=readme&utm_campaign=ozsuite-go-fcm): I reply within one working day.

## License

MIT.
