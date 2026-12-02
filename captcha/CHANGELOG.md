# Changelog

## v0.1.0 - Initial release

- Verification client for Google reCAPTCHA v2 and v3, Cloudflare Turnstile and hCaptcha.
- reCAPTCHA v3 score threshold, action and hostname checks, with per-call overrides.
- Typed errors (`*APIError` with provider error codes, `*ScoreError`, `*MismatchError`), sentinel errors and
  `IsVerificationFailure`.
- Widget and script markup as `template.HTML`.
- Standard library only.
