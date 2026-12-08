# laravelgo/openai

OpenAI API client for [Laravel Go](https://laravel.com/go). A thin adapter over the framework-independent
[openai](../../openai) core module. Part of OzSuite for Go.

Laravel Go counterpart of [`openai-php/laravel`](https://github.com/openai-php/laravel), by Nuno Maduro and Sandro Gehri.
A community package, not an official Laravel package. Laravel Go is pre-1.0, so its API may change; all framework code
lives in this module, the core does not depend on it.

## Install

```shell
go get github.com/ozkanozcan/ozsuite-go/laravelgo/openai
```

Requires Go 1.27 and Laravel Go v0.1.0 or newer; tested with v0.3.0. List the package in `bootstrap/app.go`:

```go
laravel.Options{Packages: []laravel.Package{openai.New()}}
```

Run `openai:install` to append blank `OPENAI_API_KEY` and `OPENAI_ORGANIZATION` lines to `.env` and `.env.example`
(`--path` picks another project directory).

## Use

`openai.From(ctx)` is the equivalent of the `OpenAI` facade. It builds the client once, and returns an error wrapping
`openai.ErrMissingAPIKey` when `OPENAI_API_KEY` is not set, as the PHP provider throws `ApiKeyIsMissing`:

```go
c, err := openai.From(ctx)
if err != nil {
	return err
}
resp, err := c.Responses().Create(ctx, openai.ResponseRequest{Model: "gpt-5", Input: "Hello!"})
fmt.Println(resp.OutputText())
```

All resources, streaming and request builders are those of the [core module](../../openai/README.md).

## Environment

| Variable | Default |
|---|---|
| `OPENAI_API_KEY` | required at resolution |
| `OPENAI_ORGANIZATION` | none |
| `OPENAI_PROJECT` | none |
| `OPENAI_BASE_URL` | `https://api.openai.com/v1` |
| `OPENAI_REQUEST_TIMEOUT` | `30` (seconds) |
| `OPENAI_CONNECT_TIMEOUT` | `10` (seconds) |
| `OPENAI_MAX_RETRIES` | `0` |

`openai.New(func(c *openai.Config) { c.MaxRetries = 2 })` changes the settings after the environment is read.

## Testing

```go
fake := openai.NewFake(openai.FakeJSON(openai.FakeResponseText("awesome!")))
client := laraveltest.New(t, laravel.Options{Packages: []laravel.Package{openai.WithClient(fake)}})
// ... exercise the code ...
fake.AssertSent(t, "responses", nil)
```

## Coverage (estimated 80%)

| Feature | Status |
|---|---|
| Config from the environment (key, organization, project, base URL, timeout) | done |
| Provider, single client, missing-key error | done |
| Facade equivalent | done (`From`) |
| `fake()` and assertions | done (`NewFake`, `WithClient`) |
| `openai:install` | done (no config publish; no GitHub-star prompt) |
| All endpoint resources of the core | done, see the core README |
| Containers, Skills, Vaults, Agents, Decisions, Realtime | not done |

## License

MIT. See [LICENSE](LICENSE). The package mirrors `openai-php/laravel` (MIT, Copyright (c) Nuno Maduro); its notice is in [NOTICE](NOTICE).
