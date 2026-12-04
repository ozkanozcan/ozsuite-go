# Changelog

## v0.1.0

- `Client` with `Config` (API key, organization, project, base URL, timeout, connect timeout, retries with
  `Retry-After`, extra headers). The key is redacted from `fmt`, `slog` and errors.
- Resources: Responses, Chat, Completions, Embeddings, Models, Moderations, Images, Audio, Files, FineTuning,
  Batches, Assistants, Threads (Messages, Runs with steps), VectorStores (Files, FileBatches, Search) and Conversations.
- Streaming (server-sent events) with `Stream[T]` for responses, chat, completions and runs.
- Typed answers with `OutputText`, `Content` and `DeltaContent` helpers; `ChatRequest`, `ResponseRequest` and
  `EmbeddingRequest` with an `Extra` map.
- `NewFake` with `AssertSent`, `AssertSentTimes`, `AssertNotSent` and `AssertNothingSent`.
