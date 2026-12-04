# Changelog

## v0.2.0 - Image captcha

- Image captcha in the style of `mews/captcha`: `ImageCaptcha` with the presets `default`, `flat`, `mini`, `inverse` and
  `math`, all their options, custom presets, fonts and background directories, JPEG and PNG output, two bundled OFL fonts.
- `Answer` (salted SHA-256, constant-time comparison) and `MemoryStore`, `ImgTag`, `WithCacheBuster`, `ParseColor`.
- New dependency `golang.org/x/image` (BSD-3-Clause); the `go` directive is now 1.24.0.
- `NOTICE` with the mews/captcha license and the font licenses.

## v0.1.0 - Initial release

- Verification client for Google reCAPTCHA v2 and v3, Cloudflare Turnstile and hCaptcha.
- reCAPTCHA v3 score threshold, action and hostname checks, with per-call overrides.
- Typed errors (`*APIError` with provider error codes, `*ScoreError`, `*MismatchError`), sentinel errors and
  `IsVerificationFailure`.
- Widget and script markup as `template.HTML`.
- Standard library only.
