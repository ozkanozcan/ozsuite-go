# Changelog

## v0.1.0 - Initial release

- `webpush.New(configure ...func(*Config))` Laravel Go package: reads `VAPID_SUBJECT` (default `APP_URL`), `VAPID_PUBLIC_KEY`, `VAPID_PRIVATE_KEY`, `VAPID_PEM_FILE`, `WEBPUSH_DB_TABLE`, `WEBPUSH_DB_CONNECTION` and `WEBPUSH_AUTOMATIC_PADDING`, registers a service, the migration, the `webpush` (`Message`) and `webpush_declarative` (`DeclarativeMessage`) notification channels and the `webpush:vapid` command (`--show`, `--force`).
- Migration of the PHP package's `push_subscriptions` table and the `PushSubscription` row type.
- Subscription helpers for notifiable models: `RouteFor`, `PushSubscriptions`, `UpdatePushSubscription` (an endpoint owned by another model moves), `DeletePushSubscription`, `OwnsPushSubscription` and `FindPushSubscription`.
- The channels send to every subscription of the notifiable, delete subscriptions the push service reports expired (404, 410) and dispatch `NotificationSent` and `NotificationFailed` per subscription; one failing subscription never fails the notification.
- Subscriptions stored with the legacy `aesgcm` coding are sent to as `aes128gcm`; the stored value is left as is.
- Missing VAPID keys fail each send, not the application start, so `webpush:vapid` can create them.
- Re-exports of the core types and error sentinels.

Requires core `webpush` v0.1.0 (the `require` line is raised when the core is tagged).
