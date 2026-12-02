# Changelog

## v0.1.0 - Initial release

- Laravel Go package: reads the `CAPTCHA_*` environment settings, registers the client as a service, `From(ctx)`.
- `captcha.Rule` validation rule with per-field action, score and hostname overrides.
- `captcha.Require` route middleware (header or body token).
- `captchaWidget` and `captchaScript` view functions.
- Global middleware that remembers the visitor's IP for the rule (off with `CAPTCHA_SEND_IP=false`).
