package whatsapp_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/ozkanozcan/ozsuite-go/whatsapp"
)

const (
	testToken   = "EAAtesttoken123"
	testPhoneID = "1234567890"
	okBody      = `{"messaging_product":"whatsapp","contacts":[{"input":"905551234567","wa_id":"905551234567"}],"messages":[{"id":"wamid.abc123"}]}`
)

type recorded struct {
	Method string
	Path   string
	Query  map[string]string
	Header http.Header
	Body   map[string]any
}

type reply struct {
	status int
	body   string
}

// fake is an httptest Graph API server that records requests and answers
// with the queued replies (the last one repeats).
type fake struct {
	*httptest.Server
	mu       sync.Mutex
	requests []recorded
	replies  []reply
}

func newFake(t *testing.T, replies ...reply) *fake {
	t.Helper()

	if len(replies) == 0 {
		replies = []reply{{200, okBody}}
	}
	f := &fake{replies: replies}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var body map[string]any
		_ = json.Unmarshal(raw, &body)
		query := map[string]string{}
		for k, v := range r.URL.Query() {
			query[k] = v[0]
		}

		f.mu.Lock()
		n := len(f.requests)
		f.requests = append(f.requests, recorded{Method: r.Method, Path: r.URL.Path, Query: query, Header: r.Header.Clone(), Body: body})
		rep := f.replies[min(n, len(f.replies)-1)]
		f.mu.Unlock()

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(rep.status)
		_, _ = io.WriteString(w, rep.body)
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

func newClient(t *testing.T, f *fake, mutate ...func(*whatsapp.Config)) *whatsapp.Client {
	t.Helper()

	cfg := whatsapp.Config{
		PhoneNumberID: testPhoneID, AccessToken: testToken,
		RetryTimes: 3, RetrySleep: time.Millisecond,
	}
	for _, m := range mutate {
		m(&cfg)
	}
	client, err := whatsapp.New(cfg, whatsapp.WithBaseURL(f.URL+"/v27.0"))
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	return client
}

func metaError(status, code int, message string) reply {
	b, _ := json.Marshal(map[string]any{"error": map[string]any{"message": message, "type": "OAuthException", "code": code}})

	return reply{status, string(b)}
}
