# laravelgo/webpush

Web Push notifications for [Laravel Go](https://laravel.com/go): send notifications to your users' browsers with VAPID
and encrypted payloads, store their subscriptions, and clean up expired ones. A thin adapter over the
framework-independent [webpush](../../webpush) core module. Part of OzSuite for Go. It is the Go counterpart of the PHP
package [`laravel-notification-channels/webpush`](https://github.com/laravel-notification-channels/webpush).

This is a community package, not an official Laravel package. Laravel Go is pre-1.0, so its API may change; all
framework code lives in this module, the core does not depend on it.

## Install

```shell
go get github.com/ozkanozcan/ozsuite-go/laravelgo/webpush
```

Requires Go 1.27 and Laravel Go v0.5.0. List the package in `bootstrap/app.go`:

```go
import (
	laravel "go.laravel.com"

	"github.com/ozkanozcan/ozsuite-go/laravelgo/webpush"
)

func Options() laravel.Options {
	return laravel.Options{
		Packages: []laravel.Package{webpush.New()},
	}
}
```

The package adds the `push_subscriptions` migration, so run `go run . migrate`. Then generate the VAPID keys:

```shell
go run . webpush:vapid          # writes VAPID_PUBLIC_KEY and VAPID_PRIVATE_KEY to .env
go run . webpush:vapid --show   # only prints them
```

The command refuses to replace keys that are already set unless you pass `--force`. These keys must be kept safe and
should not change: every stored subscription is tied to the public key.

`webpush.New` accepts functions that change the settings after they are read from the environment:

```go
webpush.New(func(cfg *webpush.Config) { cfg.MaxConcurrency = 50 })
```

## Configuration

Put the settings in `.env` (see [.env.example](.env.example)); the names match the PHP package.

| Variable | Default | Meaning |
| --- | --- | --- |
| `VAPID_SUBJECT` | `APP_URL` | Contact URL or `mailto:` address. Apple rejects tokens without a valid one. |
| `VAPID_PUBLIC_KEY` | none | Base64url public key, also the browser's `applicationServerKey`. |
| `VAPID_PRIVATE_KEY` | none | Base64url private key. Never logged. |
| `VAPID_PEM_FILE` | none | PEM private key (SEC1 or PKCS#8), relative to the application root. Wins over the two keys. |
| `WEBPUSH_DB_TABLE` | `push_subscriptions` | Subscriptions table. |
| `WEBPUSH_DB_CONNECTION` | default connection | Database connection of the table. |
| `WEBPUSH_AUTOMATIC_PADDING` | `true` | `true` pads payloads to 2820 bytes, `false` does not pad, or a byte count up to 4078. |

Missing or invalid VAPID settings do not stop the application, as in the PHP package, so `webpush:vapid` can run on a
fresh install. Instead every send fails with `ErrMissingVAPIDKeys`, `ErrInvalidVAPIDKeys` or `ErrInvalidSubject`, and
`webpush.From(ctx).Client()` returns that error. An invalid `WEBPUSH_AUTOMATIC_PADDING` or table name stops the
application at startup.

## Subscriptions

The notifiable model gets a `WebPushRoute` method (the `HasPushSubscriptions` trait in PHP). `RouteFor` returns the
model's morph name and key; subscriptions are stored against them, so the model needs an integer key:

```go
// models/user.go
func (u User) WebPushRoute() webpush.Route { return webpush.RouteFor(&u) }
```

Save what the browser sends you with `UpdatePushSubscription` (`updatePushSubscription` in PHP):

```go
// handlers/push_subscriptions.go
func Store(r *web.Request) *web.Response {
	var form struct {
		Endpoint string `json:"endpoint"`
		Keys     struct {
			P256DH string `json:"p256dh"`
			Auth   string `json:"auth"`
		} `json:"keys"`
		ContentEncoding string `json:"contentEncoding"`
	}
	if err := r.JSONInto(&form); err != nil {
		return web.Fail(err)
	}
	user := auth.User[models.User](r)
	_, err := webpush.UpdatePushSubscription(r, user, form.Endpoint, form.Keys.P256DH, form.Keys.Auth, form.ContentEncoding)
	if err != nil {
		return web.Fail(err)
	}

	return web.NoContent()
}
```

An endpoint the model already owns gets its keys updated; an endpoint owned by another model moves to this one, as in
PHP. The other helpers are `PushSubscriptions(ctx, &user)`, `DeletePushSubscription(ctx, &user, endpoint)`,
`OwnsPushSubscription(&user, sub)` and `FindPushSubscription(ctx, endpoint)`. A row is a `PushSubscription` (`ID`,
`SubscribableType`, `SubscribableID`, `Endpoint`, `PublicKey`, `AuthToken`, `ContentEncoding`, `CreatedAt`,
`UpdatedAt`).

The migration creates the PHP package's table: `id`, `subscribable_type` and `subscribable_id` (indexed), `endpoint`
(unique, 1024 ASCII characters, the PHP package's current length), `public_key`, `auth_token` and `content_encoding`
(nullable) and timestamps. `webpush.Migration(table, connection)` returns it for applications that register migrations
by hand.

## Notifications

A notification adds a `webpush.Message` (`WebPushMessage` in PHP) to its `Channels`:

```go
// notifications/account_approved.go
func (n AccountApproved) Messages(ctx context.Context, user *models.User) (notification.Messages, error) {
	message := webpush.NewMessage().
		WithTitle("Approved!").
		WithIcon("/approved-icon.png").
		WithBody("Your account was approved!").
		WithAction("View account", "view_account").
		WithData(map[string]any{"id": n.AccountID}).
		WithTTL(1000)

	return notification.Messages{Channels: []any{message}}, nil
}

err := notification.Queue(ctx, AccountApproved{AccountID: 42}, &user)
```

The `webpush` channel loads the user's subscriptions when it sends, so a queued notification reaches the browsers that
are subscribed at delivery time. Each subscription is one request; a failing subscription never fails the notification.
A user without subscriptions is skipped. For a Declarative Web Push message use `webpush.NewDeclarativeMessage()`; it
goes through its own channel, `webpush_declarative`, because Laravel Go picks the channel by the message's type:

```go
message := webpush.NewDeclarativeMessage().
	WithTitle("Approved!").
	WithBody("Your account was approved!").
	WithAction("View account", "view_account", "https://myapp.com/accounts").
	WithNavigate("https://myapp.com")
```

A declarative message without a title or navigate URL fails where the notification is built (`Validate`). For a
recipient that is not a model, send on demand: `notification.Routes{webpush.ChannelName: webpush.Route{Type: "team", ID: 3}}`.
The full message reference is in the [core README](../../webpush/README.md).

### Service worker and browser

```js
// public/sw.js
self.addEventListener('push', (event) => {
  const n = event.data.json()
  event.waitUntil(self.registration.showNotification(n.title, n))
})
```

```js
const registration = await navigator.serviceWorker.register('/sw.js')
const subscription = await registration.pushManager.subscribe({
  userVisibleOnly: true,
  applicationServerKey: '{{ .VapidPublicKey }}', // webpush.From(r).PublicKey()
})
await fetch('/push-subscriptions', {
  method: 'POST',
  headers: { 'Content-Type': 'application/json', 'X-CSRF-TOKEN': csrfToken },
  body: JSON.stringify({ ...subscription.toJSON(), contentEncoding: (PushManager.supportedContentEncodings || ['aes128gcm'])[0] }),
})
```

## Events and expired subscriptions

For every subscription the channel dispatches `webpush.NotificationSent` or `webpush.NotificationFailed` (the PHP events),
each with `Channel`, `Subscription`, `Report` (`Status`, `Body`, `Err`, `Expired()`) and `Message`. When the push service
answers 404 or 410 the subscription is deleted before `NotificationFailed` is dispatched, as in PHP. A failing listener is
logged and never fails the delivery.

```go
// bootstrap/app.go: Listeners: []laravel.Listener{laravel.Listen(logPushFailure)}
func logPushFailure(ctx context.Context, e webpush.NotificationFailed) error {
	slog.WarnContext(ctx, "push failed", "subscription", e.Subscription.ID, "status", e.Report.Status, "error", e.Report.Err)
	return nil
}
```

## Error handling

The channel returns an error only when it cannot send at all: missing or invalid VAPID settings, a database error, or an
invalid message. Per-subscription failures are in the events: `*webpush.APIError` (`Status`, `Origin`, `Body`,
`RetryAfter`, `Expired()`, `Permanent()`) for a refusal, `errors.Is(err, webpush.ErrExpired)` for 404 and 410, and
`ErrUnsupportedEncoding` for a subscription stored with an unknown coding. A subscription stored with the legacy `aesgcm`
coding is sent to like any other, encrypted as `aes128gcm`, and its stored `content_encoding` is left as is; the PHP
library still encrypts such subscriptions with `aesgcm`.
Local errors are permanent, so a queued notification is not retried for them.

## Testing

Tests run the real package through `laraveltest` with SQLite in memory and an `httptest` server as the push service: the
stored endpoint is the server's URL, and the test plays the browser to decrypt what arrived. No real keys and no network
are used:

```go
keys, _ := core.GenerateVAPIDKeys() // core "github.com/ozkanozcan/ozsuite-go/webpush"
client := laraveltest.New(t,
	laravel.Options{Drivers: []db.Driver{sqlite.Driver}, Packages: []laravel.Package{webpush.New()}},
	laraveltest.Env(map[string]string{
		"DATABASE_URL": "sqlite::memory:", "VAPID_SUBJECT": "mailto:test@example.com",
		"VAPID_PUBLIC_KEY": keys.PublicKey(), "VAPID_PRIVATE_KEY": keys.PrivateKey(),
	}),
	laraveltest.RefreshDatabase,
)
webpush.UpdatePushSubscription(client.Context(), &user, fake.URL+"/push/1", p256dh, auth, "")
notification.Send(client.Context(), AccountApproved{}, &user)
```

To assert on notifications without any HTTP, install `notificationtest.New(client)`; to assert on deliveries, install
`eventtest.New(client)` and check `webpush.NotificationSent` and `webpush.NotificationFailed`.

## Coverage of laravel-notification-channels/webpush

| Feature | Status |
| --- | --- |
| `WebPushChannel` | Supported (`webpush` and `webpush_declarative` channels) |
| `WebPushMessage`, `DeclarativeWebPushMessage` | Supported |
| `HasPushSubscriptions`: `pushSubscriptions`, `updatePushSubscription`, `deletePushSubscription`, `ownsPushSubscription` | Supported (generic functions over the model) |
| `PushSubscription` model, `findByEndpoint` | Supported (`PushSubscription`, `FindPushSubscription`) |
| Migration (table, connection, 1024-character endpoint) | Supported |
| `webpush:vapid` with `--show` and `--force` | Supported |
| Config `vapid.*`, `table_name`, `database_connection`, `automatic_padding` | Supported (same env names) |
| `NotificationSent`, `NotificationFailed`, expired subscription deletion | Supported |
| Custom `webpush.model` class | Not supported (use `WEBPUSH_DB_TABLE`; the row type is fixed) |
| `ReportHandlerInterface` replacement | Not supported (listen to the events instead) |
| `client_options` (Guzzle / Laravel HTTP client options) | Not supported (the core uses `net/http`) |
| `vendor:publish` of config and migrations | Not applicable (settings come from `.env`, the migration is registered) |
| Models with UUID or string keys | Not supported (the morph columns hold integers, as in the PHP migration) |
| Legacy `aesgcm` subscriptions | Not supported as a coding; such subscriptions are sent as aes128gcm |
| Sending without VAPID keys | Not supported (the send fails with `ErrMissingVAPIDKeys`) |

Laravel Go passes a channel only the route and the message, so the channel looks up the subscriptions by the route
(morph name and key) instead of receiving the PHP collection. Not verified against live push services.

## License

MIT. See [LICENSE](LICENSE). The API mirrors laravel-notification-channels/webpush (MIT, Copyright (c) Cretu Eusebiu);
its notice is in [NOTICE](NOTICE).
