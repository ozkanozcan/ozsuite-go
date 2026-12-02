# Changelog

## v0.1.0 - Initial release

- `twilio.New(Config, ...Option)` client for the Twilio REST API (version 2010-04-01) with HTTP Basic auth by Account SID plus auth token, or by API key.
- `Client.Send` for SMS, MMS, WhatsApp and Content Template messages; `Client.Call` for voice calls; `Client.FetchAccount` to verify credentials.
- `Message`, `CallMessage` and `Say`, JSON round-trippable, with `Validate`.
- `*APIError` mapping Twilio's error JSON (`code`, `message`, `more_info`, `status`) with `Permanent()` and category sentinels (`ErrAuth`, `ErrRateLimited`, `ErrInvalidNumber`, `ErrUnverifiedNumber`, `ErrRegionDisabled`, `ErrOptedOut`).
- Webhook signature validation: `Signature`, `ValidateSignature`, `ValidateRequest` (`X-Twilio-Signature`).
- Standard library only.
