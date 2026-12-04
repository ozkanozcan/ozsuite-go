package openai

import (
	"encoding/json"
	"fmt"
	"strings"
	"sync"
)

// FakeResponse is one queued fake answer. Build it with FakeJSON, FakeBytes,
// FakeStream or FakeError.
type FakeResponse struct {
	json   []byte
	bytes  []byte
	stream []json.RawMessage
	err    error
}

// FakeJSON queues a JSON body. v may be a map, a struct, a string of JSON or json.RawMessage.
func FakeJSON(v any) FakeResponse {
	switch v := v.(type) {
	case string:
		return FakeResponse{json: []byte(v)}
	case []byte:
		return FakeResponse{json: v}
	case json.RawMessage:
		return FakeResponse{json: v}
	}
	b, err := json.Marshal(v)
	if err != nil {
		return FakeResponse{err: err}
	}

	return FakeResponse{json: b}
}

// FakeBytes queues a raw body, for text to speech and file contents.
func FakeBytes(b []byte) FakeResponse { return FakeResponse{bytes: append([]byte{}, b...)} }

// FakeStream queues the events of a streamed response, in order.
func FakeStream(events ...any) FakeResponse {
	out := FakeResponse{stream: []json.RawMessage{}}
	for _, e := range events {
		fr := FakeJSON(e)
		if fr.err != nil {
			return fr
		}
		out.stream = append(out.stream, fr.json)
	}

	return out
}

// FakeError queues an API error with a status and a message.
func FakeError(status int, message string) FakeResponse {
	return FakeResponse{err: &APIError{Status: status, Message: message}}
}

// Recorded is a request the fake received.
type Recorded struct {
	// Resource is one of the Resource constants, such as "responses".
	Resource string
	// Method is the method on the resource, such as "create" or "create_stream".
	Method string
	// HTTPMethod is the HTTP verb.
	HTTPMethod string
	// Path is the request path below the base URL.
	Path string
	// Params is the JSON body, the query, or the multipart fields and file names.
	Params map[string]any
}

type fakeState struct {
	mu       sync.Mutex
	queue    []FakeResponse
	recorded []Recorded
}

func (f *fakeState) next(r *request) (FakeResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.recorded = append(f.recorded, Recorded{Resource: r.resource, Method: r.method, HTTPMethod: r.verb, Path: r.path, Params: r.recordedParams()})
	if len(f.queue) == 0 {
		return FakeResponse{}, fmt.Errorf("%w for [%s.%s]", ErrNoFakeResponse, r.resource, r.method)
	}
	resp := f.queue[0]
	f.queue = f.queue[1:]

	return resp, resp.err
}

// NewFake returns a client that never touches the network and answers from
// responses, in order, like OpenAI::fake([...]) in PHP. Every request is
// recorded for the Assert methods.
func NewFake(responses ...FakeResponse) *Client {
	return &Client{cfg: DefaultConfig("fake"), base: DefaultBaseURL, fake: &fakeState{queue: append([]FakeResponse{}, responses...)}}
}

// PushResponse queues one more fake answer. It does nothing on a real client.
func (c *Client) PushResponse(r FakeResponse) {
	if c.fake == nil {
		return
	}
	c.fake.mu.Lock()
	c.fake.queue = append(c.fake.queue, r)
	c.fake.mu.Unlock()
}

// Recorded returns the requests the fake received so far.
func (c *Client) Recorded() []Recorded {
	if c.fake == nil {
		return nil
	}
	c.fake.mu.Lock()
	defer c.fake.mu.Unlock()

	return append([]Recorded(nil), c.fake.recorded...)
}

// RemainingResponses is how many queued answers were not used yet.
func (c *Client) RemainingResponses() int {
	if c.fake == nil {
		return 0
	}
	c.fake.mu.Lock()
	defer c.fake.mu.Unlock()

	return len(c.fake.queue)
}

// TB is the part of testing.TB the assertions use.
type TB interface {
	Helper()
	Fatalf(format string, args ...any)
}

func (c *Client) count(t TB, resource string, match func(Recorded) bool) int {
	t.Helper()
	if c.fake == nil {
		t.Fatalf("openai: assertions need a client created with NewFake")
	}
	n := 0
	for _, r := range c.Recorded() {
		if r.Resource == resource && (match == nil || match(r)) {
			n++
		}
	}

	return n
}

// AssertSent fails the test unless a request to resource matching match was
// sent, like assertSent in PHP. A nil match accepts any request.
func (c *Client) AssertSent(t TB, resource string, match func(Recorded) bool) {
	t.Helper()
	if c.count(t, resource, match) == 0 {
		t.Fatalf("openai: expected a [%s] request to be sent, got %s", resource, c.summary())
	}
}

// AssertSentTimes fails the test unless exactly times matching requests were sent.
func (c *Client) AssertSentTimes(t TB, resource string, times int, match func(Recorded) bool) {
	t.Helper()
	if n := c.count(t, resource, match); n != times {
		t.Fatalf("openai: expected %d [%s] requests, found %d", times, resource, n)
	}
}

// AssertNotSent fails the test when a matching request was sent.
func (c *Client) AssertNotSent(t TB, resource string, match func(Recorded) bool) {
	t.Helper()
	if n := c.count(t, resource, match); n != 0 {
		t.Fatalf("openai: expected no matching [%s] request, found %d", resource, n)
	}
}

// AssertNothingSent fails the test when any request was sent.
func (c *Client) AssertNothingSent(t TB) {
	t.Helper()
	if c.fake == nil {
		t.Fatalf("openai: assertions need a client created with NewFake")
	}
	if len(c.Recorded()) > 0 {
		t.Fatalf("openai: unexpected requests were sent: %s", c.summary())
	}
}

func (c *Client) summary() string {
	var parts []string
	for _, r := range c.Recorded() {
		parts = append(parts, r.Resource+"."+r.Method)
	}
	if len(parts) == 0 {
		return "none"
	}

	return strings.Join(parts, ", ")
}

// FakeResponseText is a Responses API answer whose output text is text.
func FakeResponseText(text string) map[string]any {
	return map[string]any{
		"id": "resp_fake", "object": "response", "created_at": 1700000000, "status": "completed", "model": "gpt-5",
		"output": []any{map[string]any{
			"id": "msg_fake", "type": "message", "status": "completed", "role": "assistant",
			"content": []any{map[string]any{"type": "output_text", "text": text, "annotations": []any{}}},
		}},
		"usage": map[string]any{"input_tokens": 1, "output_tokens": 1, "total_tokens": 2},
	}
}

// FakeChatText is a chat completion answer whose first choice says text.
func FakeChatText(text string) map[string]any {
	return map[string]any{
		"id": "chatcmpl-fake", "object": "chat.completion", "created": 1700000000, "model": "gpt-4o",
		"choices": []any{map[string]any{"index": 0, "message": map[string]any{"role": "assistant", "content": text}, "finish_reason": "stop"}},
		"usage":   map[string]any{"prompt_tokens": 1, "completion_tokens": 1, "total_tokens": 2},
	}
}

// FakeChatStream is a streamed chat completion that spells out parts and ends with a stop event.
func FakeChatStream(parts ...string) FakeResponse {
	events := make([]any, 0, len(parts)+1)
	for i, p := range parts {
		delta := map[string]any{"content": p}
		if i == 0 {
			delta["role"] = "assistant"
		}
		events = append(events, map[string]any{
			"id": "chatcmpl-fake", "object": "chat.completion.chunk", "model": "gpt-4o",
			"choices": []any{map[string]any{"index": 0, "delta": delta, "finish_reason": nil}},
		})
	}
	events = append(events, map[string]any{
		"id": "chatcmpl-fake", "object": "chat.completion.chunk", "model": "gpt-4o",
		"choices": []any{map[string]any{"index": 0, "delta": map[string]any{}, "finish_reason": "stop"}},
	})

	return FakeStream(events...)
}

// FakeEmbeddings is an embeddings answer with one vector per input.
func FakeEmbeddings(vectors ...[]float64) map[string]any {
	data := make([]any, len(vectors))
	for i, v := range vectors {
		data[i] = map[string]any{"object": "embedding", "index": i, "embedding": v}
	}

	return map[string]any{"object": "list", "model": "text-embedding-3-small", "data": data, "usage": map[string]any{"prompt_tokens": 1, "total_tokens": 1}}
}
