# Changelog

## v0.1.0 - Initial release

- `twilio.New(configure ...func(*Config))` Laravel Go package: reads the `TWILIO_*` settings, builds the core client, registers it as a service and adds two notification channels, `twilio` (`Message`: SMS, MMS, WhatsApp, content templates) and `twilio_call` (`CallMessage`: voice calls).
- `Notifiable` interface with `TwilioNumber() string`.
- `TWILIO_ENABLED=false` turns the channels into no-ops without credentials; `TWILIO_IGNORED_ERROR_CODES` (default `21608,21211,21614,21408`, or `*`) swallows listed Twilio errors, as in the PHP package.
- `From(ctx)`, `Package.Client()`, `Package.Config()` and `Package.ValidateRequest` (webhook signature check with the configured auth token).
- Re-exports of the core types, error sentinels and signature helpers.

Requires core `twilio` v0.1.0 (the `require` line is raised when the core is tagged).
