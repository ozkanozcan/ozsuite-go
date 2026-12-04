package openai_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ozkanozcan/ozsuite-go/openai"
)

const key = "sk-test-secret-key"

type seen struct {
	Method string
	Path   string
	Query  string
	Header http.Header
	Body   []byte
}

// server answers every request with handler and records them.
type server struct {
	*httptest.Server
	mu   sync.Mutex
	reqs []seen
}

func newServer(t *testing.T, handler func(n int, w http.ResponseWriter, r *http.Request)) *server {
	t.Helper()
	s := &server{}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		s.mu.Lock()
		s.reqs = append(s.reqs, seen{r.Method, r.URL.EscapedPath(), r.URL.RawQuery, r.Header.Clone(), body})
		n := len(s.reqs) - 1
		s.mu.Unlock()
		handler(n, w, r)
	}))
	t.Cleanup(s.Close)

	return s
}

func (s *server) all() []seen {
	s.mu.Lock()
	defer s.mu.Unlock()

	return append([]seen(nil), s.reqs...)
}

func jsonReply(status int, v any) func(int, http.ResponseWriter, *http.Request) {
	return func(_ int, w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(v)
	}
}

func client(t *testing.T, s *server, mutate ...func(*openai.Config)) *openai.Client {
	t.Helper()
	cfg := openai.DefaultConfig(key)
	cfg.BaseURL = s.URL
	cfg.RetryDelay = -1
	for _, m := range mutate {
		m(&cfg)
	}
	c, err := openai.New(cfg)
	if err != nil {
		t.Fatal(err)
	}

	return c
}

func sse(events ...any) string {
	var b strings.Builder
	for _, e := range events {
		j, _ := json.Marshal(e)
		fmt.Fprintf(&b, "data: %s\n\n", j)
	}
	b.WriteString("data: [DONE]\n\n")

	return b.String()
}

func TestCreateResponseSendsHeadersAndDecodesText(t *testing.T) {
	s := newServer(t, jsonReply(200, openai.FakeResponseText("Hi there")))
	c := client(t, s, func(c *openai.Config) { c.Organization = "org-1"; c.Project = "proj-1" })

	resp, err := c.Responses().Create(context.Background(), openai.ResponseRequest{Model: "gpt-5", Input: "Hello!"})
	if err != nil {
		t.Fatal(err)
	}
	if resp.OutputText() != "Hi there" || resp.Status != "completed" || resp.Usage.TotalTokens != 2 {
		t.Fatalf("response = %+v", resp)
	}

	r := s.all()[0]
	if r.Method != "POST" || r.Path != "/responses" {
		t.Fatalf("request = %s %s", r.Method, r.Path)
	}
	for h, want := range map[string]string{"Authorization": "Bearer " + key, "Openai-Organization": "org-1", "Openai-Project": "proj-1", "Content-Type": "application/json"} {
		if got := r.Header.Get(h); got != want {
			t.Errorf("header %s = %q, want %q", h, got, want)
		}
	}
	var body map[string]any
	_ = json.Unmarshal(r.Body, &body)
	if body["model"] != "gpt-5" || body["input"] != "Hello!" || len(body) != 2 {
		t.Fatalf("body = %v", body)
	}
}

func TestMissingAPIKey(t *testing.T) {
	_, err := openai.New(openai.Config{})
	if !errors.Is(err, openai.ErrMissingAPIKey) || !errors.Is(err, openai.ErrInvalidConfig) {
		t.Fatalf("err = %v", err)
	}
}

func TestBaseURLNormalization(t *testing.T) {
	if _, err := openai.New(openai.Config{APIKey: "k", BaseURL: "ftp://x"}); !errors.Is(err, openai.ErrInvalidConfig) {
		t.Fatalf("ftp err = %v", err)
	}
	if _, err := openai.New(openai.Config{APIKey: "k", BaseURL: "api.openai.com/v1/"}); err != nil {
		t.Fatal(err)
	}
}

func TestAPIErrorFieldsAndSentinels(t *testing.T) {
	s := newServer(t, jsonReply(401, map[string]any{"error": map[string]any{
		"message": "Incorrect API key provided", "type": "invalid_request_error", "param": nil, "code": "invalid_api_key"}}))

	_, err := client(t, s).Chat().Create(context.Background(), openai.ChatRequest{Model: "m", Messages: []openai.ChatMessage{openai.User("hi")}})
	var api *openai.APIError
	if !errors.As(err, &api) {
		t.Fatalf("err = %v", err)
	}
	if api.Status != 401 || api.Type != "invalid_request_error" || api.Code != "invalid_api_key" || api.Message != "Incorrect API key provided" {
		t.Fatalf("api = %+v", api)
	}
	if !errors.Is(err, openai.ErrUnauthorized) || errors.Is(err, openai.ErrNotFound) || !errors.Is(err, &openai.APIError{Status: 401, Code: "invalid_api_key"}) {
		t.Fatal("category matching is wrong")
	}
	if strings.Contains(err.Error(), key) {
		t.Fatal("the key leaked into the error")
	}
}

func TestRetriesTransientFailures(t *testing.T) {
	s := newServer(t, func(n int, w http.ResponseWriter, r *http.Request) {
		if n < 2 {
			w.Header().Set("Retry-After", "0")
			w.WriteHeader(429)
			return
		}
		jsonReply(200, map[string]any{"object": "list", "data": []any{map[string]any{"id": "gpt-5"}}})(n, w, r)
	})
	c := client(t, s, func(c *openai.Config) { c.MaxRetries = 2 })

	models, err := c.Models().List(context.Background())
	if err != nil || models.Data[0].ID != "gpt-5" || len(s.all()) != 3 {
		t.Fatalf("models = %+v err = %v requests = %d", models, err, len(s.all()))
	}
}

func TestNoRetryByDefault(t *testing.T) {
	s := newServer(t, jsonReply(429, map[string]any{"error": map[string]any{"message": "slow down"}}))

	_, err := client(t, s).Models().List(context.Background())
	if !errors.Is(err, openai.ErrRateLimited) || len(s.all()) != 1 {
		t.Fatalf("err = %v requests = %d", err, len(s.all()))
	}
}

func TestChatStream(t *testing.T) {
	chunk := func(text string, finish any) map[string]any {
		return map[string]any{"id": "c", "choices": []any{map[string]any{"index": 0, "delta": map[string]any{"content": text}, "finish_reason": finish}}}
	}
	s := newServer(t, func(_ int, w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, sse(chunk("Hel", nil), chunk("lo", nil), chunk("", "stop")))
	})

	stream, err := client(t, s).Chat().CreateStream(context.Background(), openai.ChatRequest{Model: "gpt-4o", Messages: []openai.ChatMessage{openai.User("hi")}})
	if err != nil {
		t.Fatal(err)
	}
	var text string
	n := 0
	for chunk, err := range stream.All() {
		if err != nil {
			t.Fatal(err)
		}
		text += chunk.DeltaContent()
		n++
	}
	if text != "Hello" || n != 3 {
		t.Fatalf("text = %q n = %d", text, n)
	}
	var body map[string]any
	_ = json.Unmarshal(s.all()[0].Body, &body)
	if body["stream"] != true {
		t.Fatalf("body = %v", body)
	}
}

func TestResponseStreamTextDeltas(t *testing.T) {
	s := newServer(t, func(_ int, w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, sse(
			map[string]any{"type": "response.created", "response": map[string]any{"id": "r"}},
			map[string]any{"type": "response.output_text.delta", "delta": "Hi"},
			map[string]any{"type": "response.output_text.delta", "delta": "!"},
			map[string]any{"type": "response.completed", "response": map[string]any{"id": "r", "status": "completed"}},
		))
	})
	stream, err := client(t, s).Responses().CreateStream(context.Background(), map[string]any{"model": "gpt-5", "input": "x"})
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Close()
	var text string
	var last string
	for {
		ev, err := stream.Recv()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		text += ev.TextDelta()
		last = ev.Type
	}
	if text != "Hi!" || last != "response.completed" {
		t.Fatalf("text = %q last = %q", text, last)
	}
}

func TestErrorEventInStream(t *testing.T) {
	s := newServer(t, func(_ int, w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, sse(map[string]any{"error": map[string]any{"message": "overloaded", "type": "server_error"}}))
	})
	stream, err := client(t, s).Chat().CreateStream(context.Background(), map[string]any{"model": "m", "messages": []any{}})
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Close()
	_, err = stream.Recv()
	var api *openai.APIError
	if !errors.As(err, &api) || api.Message != "overloaded" {
		t.Fatalf("err = %v", err)
	}
}

func TestTranscriptionIsMultipart(t *testing.T) {
	s := newServer(t, jsonReply(200, map[string]any{"text": "hello world"}))

	tr, err := client(t, s).Audio().Transcribe(context.Background(),
		openai.FileUpload{Filename: "clip.mp3", Content: []byte("ID3-bytes")},
		map[string]any{"model": "whisper-1", "timestamp_granularities": []string{"word", "segment"}})
	if err != nil || tr.Text != "hello world" {
		t.Fatalf("tr = %+v err = %v", tr, err)
	}
	r := s.all()[0]
	body := string(r.Body)
	if !strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") ||
		!strings.Contains(body, `name="model"`) || !strings.Contains(body, "whisper-1") ||
		!strings.Contains(body, `name="file"; filename="clip.mp3"`) || !strings.Contains(body, "audio/mpeg") ||
		!strings.Contains(body, `name="timestamp_granularities[]"`) {
		t.Fatalf("body = %s", body)
	}
}

func TestSpeechAndFiles(t *testing.T) {
	s := newServer(t, func(n int, w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/audio/speech":
			_, _ = w.Write([]byte{1, 2, 3})
		case r.Method == "POST" && r.URL.Path == "/files":
			jsonReply(200, map[string]any{"id": "file-1", "filename": "data.jsonl", "purpose": "fine-tune"})(n, w, r)
		case r.Method == "GET" && r.URL.Path == "/files":
			jsonReply(200, map[string]any{"data": []any{map[string]any{"id": "file-1", "filename": "data.jsonl"}}})(n, w, r)
		case r.URL.Path == "/files/file-1/content":
			_, _ = io.WriteString(w, `{"a":1}`)
		case r.Method == "DELETE":
			jsonReply(200, map[string]any{"id": "file-1", "deleted": true})(n, w, r)
		}
	})
	c := client(t, s)
	ctx := context.Background()

	audio, err := c.Audio().Speech(ctx, map[string]any{"model": "tts-1", "input": "hi", "voice": "alloy"})
	if err != nil || string(audio) != "\x01\x02\x03" {
		t.Fatalf("audio = %v err = %v", audio, err)
	}
	up, err := c.Files().Upload(ctx, openai.FileUpload{Filename: "data.jsonl", Content: []byte("{}")}, "fine-tune")
	if err != nil || up.ID != "file-1" {
		t.Fatalf("upload = %+v err = %v", up, err)
	}
	list, err := c.Files().List(ctx, map[string]any{"purpose": "fine-tune", "limit": 5})
	if err != nil || list.Data[0].Filename != "data.jsonl" {
		t.Fatalf("list = %+v err = %v", list, err)
	}
	if q := s.all()[2].Query; q != "limit=5&purpose=fine-tune" {
		t.Fatalf("query = %q", q)
	}
	if b, err := c.Files().Download(ctx, "file-1"); err != nil || string(b) != `{"a":1}` {
		t.Fatalf("download = %q err = %v", b, err)
	}
	if d, err := c.Files().Delete(ctx, "file-1"); err != nil || !d.Deleted {
		t.Fatalf("delete = %+v err = %v", d, err)
	}
}

func TestBetaHeaderAndNestedPaths(t *testing.T) {
	s := newServer(t, jsonReply(200, map[string]any{"id": "run_1", "status": "queued", "data": []any{}}))
	c := client(t, s)
	ctx := context.Background()

	run, err := c.Threads().Runs().Create(ctx, "thread_1", map[string]any{"assistant_id": "asst_1"})
	if err != nil || run["status"] != "queued" {
		t.Fatalf("run = %v err = %v", run, err)
	}
	if _, err := c.VectorStores().Files().List(ctx, "vs_1", openai.ListParams{Limit: 2}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Models().List(ctx); err != nil {
		t.Fatal(err)
	}
	reqs := s.all()
	if reqs[0].Path != "/threads/thread_1/runs" || reqs[1].Path != "/vector_stores/vs_1/files" || reqs[1].Query != "limit=2" {
		t.Fatalf("requests = %+v", reqs)
	}
	if reqs[0].Header.Get("OpenAI-Beta") != "assistants=v2" || reqs[1].Header.Get("OpenAI-Beta") != "assistants=v2" {
		t.Fatal("the beta header is missing")
	}
	if reqs[2].Header.Get("OpenAI-Beta") != "" {
		t.Fatal("the beta header leaked to a stable endpoint")
	}
}

func TestIDsCannotChangeThePath(t *testing.T) {
	s := newServer(t, jsonReply(404, map[string]any{"error": map[string]any{"message": "no such model"}}))

	_, err := client(t, s).Models().Retrieve(context.Background(), "../admin")
	if !errors.Is(err, openai.ErrNotFound) || s.all()[0].Path != "/models/..%2Fadmin" {
		t.Fatalf("err = %v path = %s", err, s.all()[0].Path)
	}
}

func TestEmbeddings(t *testing.T) {
	s := newServer(t, jsonReply(200, openai.FakeEmbeddings([]float64{0.5, 1}, []float64{2, 3})))

	resp, err := client(t, s).Embeddings().Create(context.Background(), openai.EmbeddingRequest{Model: "text-embedding-3-small", Input: []string{"a", "b"}, Dimensions: 2})
	if err != nil || len(resp.Data) != 2 || resp.Data[1].Embedding[1] != 3 {
		t.Fatalf("resp = %+v err = %v", resp, err)
	}
	var body map[string]any
	_ = json.Unmarshal(s.all()[0].Body, &body)
	if body["dimensions"] != float64(2) {
		t.Fatalf("body = %v", body)
	}
}

func TestRequestExtraIsMerged(t *testing.T) {
	b, err := json.Marshal(openai.ChatRequest{Model: "m", Messages: []openai.ChatMessage{openai.System("s")}, Extra: openai.Object{"tools": []any{}, "model": "ignored"}})
	if err != nil || !strings.Contains(string(b), `"tools":[]`) || !strings.Contains(string(b), `"model":"m"`) {
		t.Fatalf("body = %s err = %v", b, err)
	}
}

func TestSecretsStayOutOfErrorsAndFormatting(t *testing.T) {
	c, err := openai.New(openai.Config{APIKey: key, BaseURL: "http://127.0.0.1:1", Timeout: 2 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.Models().List(context.Background())
	if err == nil {
		t.Fatal("nothing listens there")
	}
	for _, text := range []string{err.Error(), fmt.Sprintf("%v %+v %#v", c.Config(), c.Config(), c.Config())} {
		if strings.Contains(text, key) {
			t.Fatalf("the key leaked: %s", text)
		}
	}
	if strings.Contains(err.Error(), "127.0.0.1:1/") {
		t.Fatalf("the URL leaked: %s", err)
	}
}

func TestEmptyBodyDecodesToNilObject(t *testing.T) {
	s := newServer(t, func(_ int, w http.ResponseWriter, _ *http.Request) { w.WriteHeader(200) })

	obj, err := client(t, s).Batches().Cancel(context.Background(), "b_1")
	if err != nil || obj != nil {
		t.Fatalf("obj = %v err = %v", obj, err)
	}
}

func TestSSEReader(t *testing.T) {
	r := openai.NewSSEReader(strings.NewReader(": ping\r\nevent: response.created\r\ndata: one\r\ndata: two\r\n\r\ndata: last"))

	ev, err := r.Next()
	if err != nil || ev.Event != "response.created" || ev.Data != "one\ntwo" {
		t.Fatalf("ev = %+v err = %v", ev, err)
	}
	ev, err = r.Next()
	if err != nil || ev.Data != "last" {
		t.Fatalf("ev = %+v err = %v", ev, err)
	}
	if _, err = r.Next(); !errors.Is(err, io.EOF) {
		t.Fatalf("err = %v", err)
	}
}
