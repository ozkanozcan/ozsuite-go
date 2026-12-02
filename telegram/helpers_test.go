package telegram_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/ozkanozcan/ozsuite-go/telegram"
)

// token is the dummy token shared with the Rust crate's fixtures.
const token = "123456:AAEhBP0av28"

type recorded struct {
	Method string
	Path   string
	Header http.Header
	Body   map[string]any
}

type reply struct {
	Status int
	Body   string
}

// fake is an httptest Bot API server that records requests and answers with a
// sequence of replies (the last one repeats).
type fake struct {
	*httptest.Server
	mu       sync.Mutex
	replies  []reply
	requests []recorded
}

func newFake(t *testing.T, replies ...reply) *fake {
	t.Helper()
	if len(replies) == 0 {
		replies = []reply{{200, `{"ok":true,"result":{"message_id":42,"chat":{"id":123}}}`}}
	}

	f := &fake{replies: replies}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var body map[string]any
		_ = json.Unmarshal(raw, &body)

		f.mu.Lock()
		f.requests = append(f.requests, recorded{Method: r.Method, Path: r.URL.Path, Header: r.Header.Clone(), Body: body})
		n := len(f.requests) - 1
		if n >= len(f.replies) {
			n = len(f.replies) - 1
		}
		rep := f.replies[n]
		f.mu.Unlock()

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(rep.Status)
		_, _ = io.WriteString(w, rep.Body)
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

// newClient builds a client without retries or defaults, pointed at the fake.
func newClient(t *testing.T, f *fake, mutate ...func(*telegram.Config)) *telegram.Client {
	t.Helper()

	cfg := telegram.Config{Token: token}
	for _, m := range mutate {
		m(&cfg)
	}
	client, err := telegram.New(cfg, telegram.WithBaseURL(f.URL))
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	return client
}

func withRetry(times int, sleep time.Duration) func(*telegram.Config) {
	return func(c *telegram.Config) { c.RetryTimes, c.RetrySleep = times, sleep }
}
