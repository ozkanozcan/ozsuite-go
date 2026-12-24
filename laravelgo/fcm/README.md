# laravelgo/fcm

Firebase Cloud Messaging (FCM) push notifications for [Laravel Go](https://laravel.com/go). A thin adapter over the
framework-independent [fcm](../../fcm) core module. Part of OzSuite for Go. It is the Go counterpart of the `laravel-fcm`
Rust crate and of the PHP package
[`laravel-notification-channels/fcm`](https://github.com/laravel-notification-channels/fcm).

This is a community package, not an official Laravel package. Laravel Go is pre-1.0, so its API may change; all
framework code lives in this module, the core does not depend on it.

## Install

```shell
go get github.com/ozkanozcan/ozsuite-go/laravelgo/fcm
```

Requires Go 1.27 and Laravel Go v0.5.0. List the package in `bootstrap/app.go`:

```go
import (
	laravel "go.laravel.com"

	"github.com/ozkanozcan/ozsuite-go/laravelgo/fcm"
)

func Options() laravel.Options {
	return laravel.Options{
		Packages: []laravel.Package{fcm.New()},
	}
}
```

`fcm.New` accepts functions that change the settings after they are read from the environment:

```go
fcm.New(func(cfg *fcm.Config) { cfg.MaxConcurrency = 50 })
```

## Configuration

Download a service account key (Firebase console, Project settings, Service accounts). Put the settings in `.env` (see
[.env.example](.env.example)); the names match the Rust crate. `Register` returns an error, so the application refuses to
start, when no project has credentials or a key is unusable.

| Variable | Default | Meaning |
| --- | --- | --- |
| `FCM_CREDENTIALS` (or `FIREBASE_CREDENTIALS`) | none | Path of the service account JSON file. |
| `FCM_CREDENTIALS_JSON` | none | The service account JSON itself. Wins over the path. Never logged. |
| `FCM_PROJECT_ID` (or `FIREBASE_PROJECT`) | `project_id` of the key | Firebase project id. |
| `FCM_PROJECTS` | none | Names of extra projects, comma separated (see [Several Firebase projects](#several-firebase-projects)). |
| `FCM_API_URL` | `https://fcm.googleapis.com` | API base URL, for proxies and tests. Also `Config.BaseURL`. |
| `FCM_TOKEN_URL` | `token_uri` of the key | OAuth2 token endpoint, for tests. Also `Config.TokenURL`. |
| `FCM_TIMEOUT` | `30` | Request timeout in seconds. |
| `FCM_CONNECT_TIMEOUT` | `10` | Connect timeout in seconds. |
| `FCM_MAX_CONCURRENCY` | `20` | Tokens a multicast sends to at the same time. |
| `FCM_PROXY` | none | Proxy URL. |
| `FCM_LOGGING` | `false` | One debug log line per request (device tokens and contents are never logged). |

## Notifications

The notifiable implements `fcm.Notifiable` (`routeNotificationForFcm` in PHP) and returns its device tokens, one or many.
A notification adds an `fcm.Message` to its `Channels`:

```go
// models/user.go
func (u User) FCMTokens() []string { return u.DeviceTokens }

// notifications/account_activated.go
func (n AccountActivated) Messages(ctx context.Context, user *models.User) (notification.Messages, error) {
	message := fcm.NewMessage().
		WithNotification("Account Activated", "Your account has been activated.").
		WithImage("https://example.com/url-to-image-here.png").
		WithData(map[string]string{"data1": "value", "data2": "value2"}).
		WithAndroid(map[string]any{
			"notification": map[string]any{"color": "#0A0A0A", "sound": "default"},
			"fcm_options":  map[string]any{"analytics_label": "analytics"},
		}).
		WithAPNS(map[string]any{"payload": map[string]any{"aps": map[string]any{"sound": "default"}}})

	return notification.Messages{Channels: []any{message}}, nil
}

err := notification.Queue(ctx, AccountActivated{}, &user)
```

Each token is its own request; one failing token never stops the others. No tokens, or only empty ones, skip the channel
for that user. A message needs a notification, data or a custom section (`Validate()`), so an empty one fails where the
notification is built. Messages round-trip through JSON, so they can be queued. See the [core README](../../fcm/README.md)
for the full message reference: `Name`, `Token`, `Topic`, `Condition`, `Data`, `Notification`, `Android`, `APNS`,
`Webpush`, `FCMOptions`, `Custom` and `Project`.

### Topics and conditions

Topics use a channel of their own, `fcm_topic` (`FcmTopicChannel` in PHP). Laravel Go picks the channel by the message's
type, so wrap the message with `fcm.ForTopic`, which gives an `fcm.TopicMessage`:

```go
func (blogCreated) Messages(context.Context, *models.User) (notification.Messages, error) {
	message := fcm.NewMessage().WithNotification("New post", "Read it now").WithTopic("news")

	return notification.Messages{Channels: []any{fcm.ForTopic(message)}}, nil
}

// The notifiable names the topic; return fcm.MessageRoute to use the Topic or Condition of the message.
func (u Subscriber) FCMTopic() string { return fcm.MessageRoute }
```

For the PHP `Notification::route('fcm-topic', 'news')` style, send to an on-demand recipient:

```go
notification.Send(ctx, blogCreated{}, notification.Routes{fcm.TopicChannelName: "news"})
notification.Send(ctx, accountActivated{}, notification.Routes{fcm.ChannelName: fcm.Route(tokens...)})
```

## Several Firebase projects

The PHP package lets a message bring its own Firebase client. Here the application configures named projects and the
message names one. Add the names to `FCM_PROJECTS` and give each its own variables, where `NAME` is the upper-cased name
with every non-alphanumeric character turned into `_`:

```dotenv
FCM_PROJECTS=admin,eu-west
FCM_ADMIN_CREDENTIALS=storage/app/admin-service-account.json
FCM_EU_WEST_CREDENTIALS_JSON={"type":"service_account", ...}
FCM_EU_WEST_PROJECT_ID=my-eu-project
```

```go
fcm.NewMessage().WithNotification("Alert", "Check the dashboard").WithProject("admin")
```

A named project shares the HTTP settings (timeouts, proxy, concurrency) and URLs of the default one. An unknown name
fails the send. When only named projects are configured, the default client is nil.

## Handling failed tokens

When FCM refuses a target, the channel dispatches an `fcm.NotificationFailed` event, the counterpart of Laravel's
`NotificationFailed` with its `report`, and still finishes successfully so a dead token never fails a notification that
reached other devices. Use it to delete expired tokens:

```go
// bootstrap/app.go: Listeners: []laravel.Listener{laravel.Listen(forgetDeadTokens)}
func forgetDeadTokens(ctx context.Context, e fcm.NotificationFailed) error {
	if e.Report.HasInvalidToken() {
		return db.DeleteDeviceToken(ctx, e.Report.Target.Value)
	}

	return nil
}
```

The event holds `Channel` (`fcm` or `fcm_topic`), `Project` and the `Report` (`Target`, `Err`). `HasInvalidToken()` is true
for `UNREGISTERED`, and for `INVALID_ARGUMENT` when FCM blames `message.token`; a payload problem is also
`INVALID_ARGUMENT` but does not mean the token is dead. Laravel Go passes only the route and the message to a channel,
so unlike PHP the event does not carry the notifiable; delete by token. A failing listener is logged and never fails the
delivery, because a queued retry would send to the other devices again.

An authentication failure (a refused service account key) is different: it fails the delivery with `*fcm.AuthError`, so
a queued notification is retried or reported.

## Using the client directly

```go
client := fcm.From(ctx) // panics when the package is not installed, like laravel.ServicesOf
admin := fcm.FromProject(ctx, "admin")

name, err := client.Send(ctx, fcm.NewMessage().WithNotification("Hi", "There").WithToken(token))
err = client.Validate(ctx, message.WithToken(token)) // validate_only: nothing is delivered
report, err := client.SendMulticast(ctx, message, tokens)
```

The adapter re-exports `Client`, `Message`, `Notification`, `Target`, `SendReport`, `MulticastReport`, `APIError`,
`AuthError`, `ErrorCode` and the error sentinels, so applications import one package.

## Error handling

FCM refusals are `*fcm.APIError` values (`Status`, `Code`, `Message`, `GoogleStatus`, `Fields`, `RetryAfter`). Match them
with `errors.Is(err, fcm.ErrUnregistered)` (also `ErrInvalidArgument`, `ErrQuotaExceeded`, `ErrUnavailable`, `ErrInternal`,
`ErrSenderIDMismatch`, `ErrThirdPartyAuth`, `ErrThirdPartyPermissionDenied`) or with
`errors.Is(err, &fcm.APIError{Code: fcm.CodeQuotaExceeded})`. Errors have `Permanent() bool`: true for local validation
errors and HTTP 4xx answers (except 408 and 429), false for quota errors, server errors and transport failures.

## Testing

Tests run the real package against an `httptest` server through `laraveltest`, with a throwaway RSA key and no real
credentials:

```go
fake := httptest.NewServer(...) // answers /token and the FCM send endpoint
client := laraveltest.New(t,
	laravel.Options{Packages: []laravel.Package{fcm.New()}},
	laraveltest.Env(map[string]string{
		"FCM_CREDENTIALS_JSON": keyJSON, "FCM_API_URL": fake.URL, "FCM_TOKEN_URL": fake.URL + "/token",
	}),
)
notification.Send(client.Context(), AccountActivated{}, &user)
```

To assert on notifications without any HTTP, install `notificationtest.New(client)`; to assert on failures, install
`eventtest.New(client)` and check `fcm.NotificationFailed`.

## Not covered

Compared with the Rust crate: there is no `fcm:test` console command (use `client.Validate` and `client.Send` from your
own command). The PHP package splits tokens into groups of 500; the HTTP v1 API has no batch endpoint, so each token is
one request and `FCM_MAX_CONCURRENCY` bounds how many run together. Not verified against a live Firebase project.

## License

MIT.
