# Changelog

## v0.1.0 - Initial release

- `fcm.New(configure ...func(*Config))` Laravel Go package: reads the `FCM_*` settings (with the `FIREBASE_*` names of the PHP ecosystem as fallbacks), builds a core client for the default project and for each named project in `FCM_PROJECTS`, registers them as a service and adds two notification channels, `fcm` (`Message`: device tokens, one request per token, multicast) and `fcm_topic` (`TopicMessage`: topics and conditions).
- `Notifiable` (`FCMTokens() []string`) and `TopicNotifiable` (`FCMTopic() string`, or `MessageRoute` to use the message's own topic or condition); `Route` builds an on-demand route.
- `NotificationFailed` event, dispatched for every target FCM refuses, with the send report so applications can delete dead tokens (`HasInvalidToken`). The notification itself still succeeds.
- Named projects, selected per message with `Message.Project` (`WithProject`).
- `From(ctx)`, `FromProject(ctx, name)`, `Package.Client()`, `Package.Project(name)` and `Package.Config()`.
- Re-exports of the core types and error sentinels.

Requires core `fcm` v0.1.0 (the `require` line is raised when the core is tagged).
