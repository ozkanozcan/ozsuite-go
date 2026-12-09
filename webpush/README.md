# webpush

[Web Push](https://developer.mozilla.org/en-US/docs/Web/API/Push_API) for Go: send notifications to browsers with
VAPID authentication ([RFC 8292](https://www.rfc-editor.org/rfc/rfc8292)) and encrypted payloads
([RFC 8291](https://www.rfc-editor.org/rfc/rfc8291), `aes128gcm` of [RFC 8188](https://www.rfc-editor.org/rfc/rfc8188)).
Standard library only, no framework needed. Part of OzSuite for Go. It is the Go counterpart of the PHP package
[`laravel-notification-channels/webpush`](https://github.com/laravel-notification-channels/webpush) and of the library
it wraps, [`minishlink/web-push`](https://github.com/web-push-libs/web-push-php).

For Laravel Go notifications use the adapter module, see [laravelgo/webpush](../laravelgo/webpush).
This is a community package, not an official Laravel package.

**Laravel Go compatibility:** the adapter module [laravelgo/webpush](../laravelgo/webpush) requires Laravel Go v0.3.0
since v0.1.0.

## Install

```shell
go get github.com/ozkanozcan/ozsuite-go/webpush
```

Requires Go 1.24 or newer.

## Usage

```go
// Once: create the VAPID key pair and keep it (the browser's subscriptions are tied to it).
keys, err := webpush.GenerateVAPIDKeys()
fmt.Println(keys.PublicKey(), keys.PrivateKey())

// Later: load it and build a client.
keys, err := webpush.LoadVAPIDKeys(os.Getenv("VAPID_PUBLIC_KEY"), os.Getenv("VAPID_PRIVATE_KEY"))
client, err := webpush.New(webpush.Config{Subject: "mailto:admin@example.com", Keys: keys})
if err != nil {
	return err // wraps webpush.ErrInvalidConfig or webpush.ErrInvalidVAPIDKeys
}

// The JSON of PushSubscription.toJSON() that the browser posted to you.
sub, err := webpush.ParseSubscription(body)

message := webpush.NewMessage().
	WithTitle("Approved!").
	WithIcon("/approved-icon.png").
	WithBody("Your account was approved!").
	WithAction("View account", "view_account").
	WithData(map[string]any{"id": 42}).
	WithTTL(1000)

report, err := client.SendMessage(ctx, sub, message)
if report.Expired() {
	// 404 or 410: the browser unsubscribed, delete the subscription
}

// Many subscriptions: one request each, bounded concurrency, a report per subscription in order.
reports := client.SendMany(ctx, subs, payload, webpush.Options{Urgency: webpush.UrgencyHigh})
```

`Config` also takes the keys as strings (`PublicKey`, `PrivateKey`) or a PEM file (`PEMFile`, SEC1 `EC PRIVATE KEY` or
PKCS#8 `PRIVATE KEY`), `Padding`, `Expiration` (VAPID token lifetime, 12 hours by default, at most 24),
`Timeout` and `MaxConcurrency` (default 20). `WithHTTPClient`, `WithLogger` and `WithClock` are the options.
`Config.String()` and `%#v` redact the private key.

### Keys

`LoadVAPIDKeys` reads the format the PHP package, the npm `web-push` tool and most guides print: a 65-byte uncompressed
public key and a 32-byte private scalar, base64url. Padded, unpadded and standard base64 are all accepted, and the public
key must belong to the private key. `ParseVAPIDKeysPEM` and `LoadVAPIDKeysFile` read PEM keys. `keys.PublicKey()` is the
`applicationServerKey` for the browser.

### Messages

`Message` (`WebPushMessage` in PHP) has `WithTitle`, `WithBody`, `WithIcon`, `WithBadge`, `WithImage`,
`WithAction(title, action[, icon])`, `WithData`, `WithDir`, `WithLang`, `WithRenotify`, `WithRequireInteraction`,
`WithTag` and `WithVibrate`, and the delivery options `WithTTL`, `WithUrgency`, `WithTopic` and `WithOptions`.
`Payload()` gives the same JSON as the PHP `toArray()` (false, zero and empty values left out, options excluded), so a
service worker written for the PHP package works unchanged.

`DeclarativeMessage` (`DeclarativeWebPushMessage` in PHP) is a
[Declarative Web Push](https://www.w3.org/TR/push-api/#declarative-push-message) message, which a browser can show
without a service worker: `{"web_push": 8030, "notification": {...}, "mutable": ...}`. It adds `WithNavigate`
(required, as is the title), `WithAction(title, action, navigate[, icon])`, `WithMutable`, `WithSilent` and
`WithTimestamp`. Its content type is `application/json`, the PHP package's default; set `Options.ContentType` for
another. Both types have `Validate()` and round-trip through JSON.

### Padding

Payloads are padded before encryption so the push service cannot guess the content from its length. `Config.Padding`
follows `automatic_padding` of the PHP package: the zero value `PadCompat` pads to 2820 bytes (`true`), `NoPadding` adds
only the record delimiter (`false`, needed by Firefox for Android with v1 endpoints), and `PadTo(n)` pads to `n` bytes.
`ParsePadding` reads `"true"`, `"false"` or a number. Payloads may be at most 4078 bytes.

### Service worker and browser

```js
// sw.js
self.addEventListener('push', (event) => {
  const n = event.data.json()
  event.waitUntil(self.registration.showNotification(n.title, n))
})
self.addEventListener('notificationclick', (event) => {
  event.notification.close()
  if (event.action === 'view_account') event.waitUntil(clients.openWindow('/account'))
})
```

```js
// Your page: subscribe and send the subscription to your server.
const registration = await navigator.serviceWorker.register('/sw.js')
const subscription = await registration.pushManager.subscribe({
  userVisibleOnly: true,
  applicationServerKey: 'VAPID_PUBLIC_KEY value',
})
await fetch('/push-subscriptions', {
  method: 'POST',
  headers: { 'Content-Type': 'application/json' },
  body: JSON.stringify(subscription), // {endpoint, keys: {p256dh, auth}}
})
```

## Error handling

A non-2xx answer is a `*webpush.APIError` (`Status`, `Origin`, `Body`, `RetryAfter`), also stored in `Report.Err`.
`Expired()` and `errors.Is(err, webpush.ErrExpired)` are true for 404 and 410: delete the subscription. `Permanent()` is
true for 4xx answers except 408 and 429 (413 means the payload is too large for that push service); 429 and 5xx are
transient. Transport errors keep `context.Canceled` and `context.DeadlineExceeded` for `errors.Is`. Errors never contain
the full endpoint, which is a secret capability URL, only its origin.

Local problems wrap the sentinels `ErrInvalidConfig`, `ErrMissingVAPIDKeys`, `ErrInvalidVAPIDKeys`, `ErrInvalidSubject`,
`ErrInvalidSubscription`, `ErrUnsupportedEncoding`, `ErrPayloadTooLarge`, `ErrInvalidOptions`, `ErrTitleRequired` and
`ErrNavigateRequired`; all are permanent. `webpush.IsPermanent(err)` checks any of them.

The legacy `aesgcm` content coding is not implemented as a coding. A subscription that asks for it is accepted and sent
to with `aes128gcm` (`Content-Encoding: aes128gcm`): the coding is the sender's choice and every current browser
decrypts it. The PHP library still encrypts such subscriptions with `aesgcm`. Only unknown codings, such as `br`, fail
with `ErrUnsupportedEncoding` before any request.

## Testing

The test suite never touches the network. It checks the encryption byte for byte against the example of RFC 8291
(section 5 and Appendix A), plays the browser to decrypt what the client posted (padding included), verifies the VAPID
JWT signature with the public key, and runs every status path against `httptest` servers. In your own tests, point
subscriptions at an `httptest.Server` URL: the client posts to the endpoint as it is.

## Coverage of laravel-notification-channels/webpush

| Feature | Status |
| --- | --- |
| `WebPushMessage` methods and JSON shape | Supported (`Message`) |
| `DeclarativeWebPushMessage` and its validation | Supported (`DeclarativeMessage`) |
| Options `TTL`, `urgency`, `topic`, `contentType` | Supported |
| VAPID with public and private key, PEM file, subject | Supported |
| VAPID key generation (`webpush:vapid`) | Supported (`GenerateVAPIDKeys`; the command is in the adapter) |
| `aes128gcm` encryption and automatic padding (`true`, `false`, bytes) | Supported |
| Expired subscription detection (404, 410) | Supported (`Report.Expired`) |
| Sending to many subscriptions | Supported (`SendMany`, concurrent instead of PHP's batches) |
| Legacy `aesgcm` content coding | Not supported as a coding; such subscriptions are sent as aes128gcm |
| Sending without VAPID | Not supported (every current browser requires VAPID) |
| Per-message VAPID override (`$auth` of `queueNotification`) | Not supported (one client per key pair) |
| Guzzle `client_options` | Use `WithHTTPClient` |
| Laravel notification channel, model, migration, events | In the adapter |

The VAPID audience is the origin of the endpoint with its port, as RFC 8292 defines it; the PHP library drops the port.
Not verified against live push services; the encryption is checked against the RFC example.

## Support and custom work

This package is built and maintained by [Özkan Özcan](https://ozkanozcan.com). See it running in the
[live demo](https://godemo.ozkanozcan.com).

Need a fix sooner, a custom feature, a port of another Laravel package, or a project moved to Laravel Go?
[Hire me](https://ozkanozcan.com/laravel-rust/?utm_source=github&utm_medium=readme&utm_campaign=ozsuite-go-webpush): I reply within one working day.

## License

MIT. See [LICENSE](LICENSE). The API mirrors laravel-notification-channels/webpush (MIT, Copyright (c) Cretu Eusebiu);
its notice is in [NOTICE](NOTICE).
