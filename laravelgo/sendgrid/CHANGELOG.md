# Changelog

## v0.1.0 - Initial release

- `sendgrid` mailer for Laravel Go: a `mail.Transport` registered with `app.Mailer("sendgrid", ...)`.
- Settings from `SENDGRID_API_KEY`, `SENDGRID_ENDPOINT`, `SENDGRID_TIMEOUT`.
- `sendgrid.Options` transport option (templates, categories, custom args, sandbox mode, ...) that survives queueing.
- Conversion of recipients, cc/bcc, reply-to, headers, tags, attachments and inline images.
- Rejections returned as `*mail.RejectedError` wrapping `*APIError`, so queued mail stops retrying on permanent 4xx.
