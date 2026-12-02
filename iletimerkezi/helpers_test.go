package iletimerkezi_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/ozkanozcan/ozsuite-go/iletimerkezi"
)

type recorded struct {
	Method string
	Path   string
	Header http.Header
	Body   map[string]any
}

// fake is an httptest İleti Merkezi server that records requests and answers with a fixed status and body.
type fake struct {
	*httptest.Server
	mu       sync.Mutex
	requests []recorded
}

func newFake(t *testing.T, status int, response string) *fake {
	t.Helper()

	f := &fake{}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var body map[string]any
		_ = json.Unmarshal(raw, &body)

		f.mu.Lock()
		f.requests = append(f.requests, recorded{Method: r.Method, Path: r.URL.Path, Header: r.Header.Clone(), Body: body})
		f.mu.Unlock()

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, response)
	}))
	t.Cleanup(f.Close)

	return f
}

func (f *fake) last(t *testing.T) recorded {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.requests) == 0 {
		t.Fatal("no request reached the fake server")
	}

	return f.requests[len(f.requests)-1]
}

func (f *fake) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()

	return len(f.requests)
}

// order returns request.order of the last request.
func (f *fake) order(t *testing.T) map[string]any {
	t.Helper()
	req, _ := f.last(t).Body["request"].(map[string]any)
	order, _ := req["order"].(map[string]any)

	return order
}

func okOrder(id string) string {
	return `{"response":{"status":{"code":"200","message":"İşlem başarılı"},"order":{"id":"` + id + `"}}}`
}

func statusBody(code string) string {
	return `{"response":{"status":{"code":` + code + `,"message":"msg"}}}`
}

func newClient(t *testing.T, f *fake, mutate ...func(*iletimerkezi.Config)) *iletimerkezi.Client {
	t.Helper()

	cfg := iletimerkezi.Config{Key: "the-key", Hash: "the-hash", Sender: "MYBRAND"}
	for _, m := range mutate {
		m(&cfg)
	}
	client, err := iletimerkezi.New(cfg, iletimerkezi.WithBaseURL(f.URL))
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	return client
}
