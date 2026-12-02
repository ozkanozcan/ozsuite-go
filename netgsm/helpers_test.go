package netgsm_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/ozkanozcan/ozsuite-go/netgsm"
)

// basicAuth is base64("8500000000:secret-password").
const basicAuth = "Basic ODUwMDAwMDAwMDpzZWNyZXQtcGFzc3dvcmQ="

type recorded struct {
	Method string
	Path   string
	Header http.Header
	Body   map[string]any
}

// fake is an httptest NetGSM server that records requests and answers with a fixed status and body.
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

func newClient(t *testing.T, f *fake, mutate ...func(*netgsm.Config)) *netgsm.Client {
	t.Helper()

	cfg := netgsm.Config{Usercode: "8500000000", Password: "secret-password", Header: "MYBRAND"}
	for _, m := range mutate {
		m(&cfg)
	}
	client, err := netgsm.New(cfg, netgsm.WithBaseURL(f.URL))
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	return client
}
