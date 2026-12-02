package mutlucell_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/ozkanozcan/ozsuite-go/mutlucell"
)

const xmlDecl = `<?xml version="1.0" encoding="UTF-8"?>`

type recorded struct {
	Method string
	Path   string
	Header http.Header
	Body   string
}

// fake is an httptest Mutlucell server that records requests and answers with a fixed status and body.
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

		f.mu.Lock()
		f.requests = append(f.requests, recorded{Method: r.Method, Path: r.URL.Path, Header: r.Header.Clone(), Body: string(raw)})
		f.mu.Unlock()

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

func newClient(t *testing.T, f *fake, mutate ...func(*mutlucell.Config)) *mutlucell.Client {
	t.Helper()

	cfg := mutlucell.Config{Username: "user", Password: "secret-password", Originator: "MYBRAND"}
	for _, m := range mutate {
		m(&cfg)
	}
	client, err := mutlucell.New(cfg, mutlucell.WithBaseURL(f.URL))
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	return client
}
