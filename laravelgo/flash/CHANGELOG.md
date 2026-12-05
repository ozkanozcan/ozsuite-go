# Changelog

## v0.1.0 - Initial release

- Laravel Go package: reads the `FLASH_*` environment variables, registers the `Package` service, a `web`
  middleware and the template functions `flashMessage`, `flashMessageWith` and `flashMessages`.
- `For` returns the request's notifier (`flash()` of the PHP package); `Pending` returns the messages to show.
- `SessionStore`: messages in the session under the `flash_notification` key.
- Core types, levels, styles and helpers re-exported from `github.com/ozkanozcan/ozsuite-go/flash`.
