# Changelog

## v0.2.0 - Image captcha

- `captcha.NewImage()` package, the counterpart of `mews/captcha`: routes `GET /captcha/{config}` (session) and
  `GET /captcha/api/{config}` (key, img, sensitive; cache), `ImageRule` and `ImageAPIRule`, `CheckImage`,
  `CheckImageAPI`, `ImageSrc`, the `captchaSrc` and `captchaImg` view functions and the `CAPTCHA_IMAGE_*` settings.
- Requires the core module v0.2.0.
- `NOTICE` with the mews/captcha attribution.

## v0.1.0 - Initial release

- Laravel Go package: reads the `CAPTCHA_*` environment settings, registers the client as a service, `From(ctx)`.
- `captcha.Rule` validation rule with per-field action, score and hostname overrides.
- `captcha.Require` route middleware (header or body token).
- `captchaWidget` and `captchaScript` view functions.
- Global middleware that remembers the visitor's IP for the rule (off with `CAPTCHA_SEND_IP=false`).
