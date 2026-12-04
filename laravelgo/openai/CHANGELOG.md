# Changelog

## v0.1.0

Unreleased.

- `openai.New()` package for Laravel Go: reads `OPENAI_API_KEY`, `OPENAI_ORGANIZATION`, `OPENAI_PROJECT`,
  `OPENAI_BASE_URL`, `OPENAI_REQUEST_TIMEOUT`, `OPENAI_CONNECT_TIMEOUT` and `OPENAI_MAX_RETRIES`, builds the client on
  first use (a missing key is an error at resolution, like the PHP provider) and registers it as a service.
- `openai.From(ctx)` as the facade equivalent, `openai.WithClient` and `openai.NewFake` for tests.
- `openai:install` command that appends the variables to `.env` and `.env.example`.
