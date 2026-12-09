# openai

An OpenAI API client for Go with streaming and a test fake. Part of OzSuite for Go.

Laravel Go counterpart of [`openai-php/laravel`](https://github.com/openai-php/laravel) and the
[`openai-php/client`](https://github.com/openai-php/client) it wraps, by Nuno Maduro and Sandro Gehri.
A community package, not an official Laravel package. The core uses only the Go standard library; the Laravel Go
adapter is [`laravelgo/openai`](../laravelgo/openai).

**Laravel Go compatibility:** the adapter module [laravelgo/openai](../laravelgo/openai) requires Laravel Go v0.3.0
since v0.1.1.

## Install

```shell
go get github.com/ozkanozcan/ozsuite-go/openai
```

## Use

```go
c, err := openai.New(openai.Config{APIKey: os.Getenv("OPENAI_API_KEY"), Organization: "org-...", Timeout: 30 * time.Second})

resp, err := c.Responses().Create(ctx, openai.ResponseRequest{Model: "gpt-5", Input: "Hello!"})
fmt.Println(resp.OutputText())

completion, err := c.Chat().Create(ctx, openai.ChatRequest{Model: "gpt-4o", Messages: []openai.ChatMessage{openai.User("Hi")}})
fmt.Println(completion.Content())
```

Parameters are anything that encodes to a JSON object: a struct, or `map[string]any` like a PHP array.

Streaming:

```go
stream, err := c.Chat().CreateStream(ctx, req)
for chunk, err := range stream.All() { // closes the stream at the end
	if err != nil { return err }
	fmt.Print(chunk.DeltaContent())
}
```

Files, audio and images take `openai.FileUpload{Filename, Content, ContentType}`.

## Config

| Field | Environment variable (adapter) | Default |
|---|---|---|
| `APIKey` | `OPENAI_API_KEY` | required |
| `Organization` | `OPENAI_ORGANIZATION` | none |
| `Project` | `OPENAI_PROJECT` | none |
| `BaseURL` | `OPENAI_BASE_URL` | `https://api.openai.com/v1` |
| `Timeout` | `OPENAI_REQUEST_TIMEOUT` (seconds) | 30s |
| `ConnectTimeout` | `OPENAI_CONNECT_TIMEOUT` (seconds) | 10s |
| `MaxRetries` | `OPENAI_MAX_RETRIES` | 0 |

## Testing

```go
c := openai.NewFake(openai.FakeJSON(openai.FakeResponseText("awesome!")))
// ... run the code under test with c ...
c.AssertSent(t, openai.ResourceResponses, func(r openai.Recorded) bool { return r.Params["model"] == "gpt-5" })
c.AssertNotSent(t, openai.ResourceChat, nil)
```

Also `FakeBytes`, `FakeStream`, `FakeChatStream`, `FakeError`, `FakeChatText`, `FakeEmbeddings`.

## Coverage of the PHP package (estimated 80%)

| Feature | Status |
|---|---|
| Config: key, organization, project, base URI, timeout | done |
| Missing-key error | done (`ErrMissingAPIKey`) |
| `fake()` and the `assertSent` family | done |
| Responses, Chat, Completions, Embeddings, Models, Moderations | done, with streaming |
| Images, Audio, Files, Fine-tuning, Batches | done |
| Assistants, Threads, Messages, Runs, Vector stores, Conversations | done |
| Typed response objects | partial (core types typed, the rest `map[string]any`) |
| Containers, Skills, Vaults, Agents, Decisions, Realtime | not done |
| Edits, FineTunes (legacy) | not applicable |

Official API reference: <https://platform.openai.com/docs/api-reference>, spec at <https://github.com/openai/openai-openapi>.

## Support and custom work

This package is built and maintained by [Özkan Özcan](https://ozkanozcan.com). See it running in the
[live demo](https://godemo.ozkanozcan.com).

Need a fix sooner, a custom feature, a port of another Laravel package, or a project moved to Laravel Go?
[Hire me](https://ozkanozcan.com/laravel-rust/?utm_source=github&utm_medium=readme&utm_campaign=ozsuite-go-openai): I reply within one working day.

## License

MIT. See [LICENSE](LICENSE). The package mirrors `openai-php/laravel` (MIT, Copyright (c) Nuno Maduro); its notice is in [NOTICE](NOTICE).
