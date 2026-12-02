# Changelog

## v0.1.0 - Initial release

- SendGrid v3 Mail Send client (`POST /v3/mail/send`) using only the standard library.
- `Mail` with personalizations (to, cc, bcc, de-duplicated), from, reply-to (`reply_to` or `reply_to_list`), subject,
  text and HTML content, attachments and inline images, headers, tags (sent as custom args).
- `Options`: template id and dynamic template data, categories, custom args, send_at, batch id, ASM, IP pool, mail and
  tracking settings, sandbox mode, raw extra fields.
- Typed errors: `*APIError` with `Permanent()` and category sentinels (`ErrAuth`, `ErrBadRequest`, `ErrRateLimited`,
  `ErrServer`), plus permanent sentinel errors for local validation.
- `WithHTTPClient`, `WithBaseURL` (EU endpoint constant), redirects never followed, API key redacted from output.
