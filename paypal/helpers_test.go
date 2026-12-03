package paypal_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ozkanozcan/ozsuite-go/paypal"
)

// rec is one recorded API request (token requests are counted, not recorded).
type rec struct {
	Method string
	Path   string
	Query  string
	Header http.Header
	Body   []byte
}

func (r rec) JSON(t *testing.T) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal(r.Body, &out); err != nil {
		t.Fatalf("body is not a JSON object: %q (%v)", r.Body, err)
	}

	return out
}

type fakePayPal struct {
	*httptest.Server
	mu       sync.Mutex
	reqs     []rec
	apiCount int
	tokens   atomic.Int32
	// reply answers an API request; nil answers 200 {}.
	reply func(n int, r rec) (int, string)
	// tokenExpires is expires_in of token answers (default 32400).
	tokenExpires int
}

func newFake(t *testing.T, reply func(n int, r rec) (int, string)) *fakePayPal {
	t.Helper()
	f := &fakePayPal{reply: reply, tokenExpires: 32400}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		if r.URL.Path == "/v1/oauth2/token" {
			n := f.tokens.Add(1)
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(200)
			_, _ = io.WriteString(w, `{"access_token":"tok-`+itoa(int(n))+`","token_type":"Bearer","app_id":"APP-TEST","expires_in":`+itoa(f.tokenExpires)+`}`)
			f.mu.Lock()
			f.reqs = append(f.reqs, rec{Method: r.Method, Path: r.URL.Path, Query: r.URL.RawQuery, Header: r.Header.Clone(), Body: raw})
			f.mu.Unlock()

			return
		}
		f.mu.Lock()
		current := rec{Method: r.Method, Path: r.URL.Path, Query: r.URL.RawQuery, Header: r.Header.Clone(), Body: raw}
		f.reqs = append(f.reqs, current)
		f.apiCount++
		n := f.apiCount
		f.mu.Unlock()
		status, body := 200, "{}"
		if f.reply != nil {
			status, body = f.reply(n, current)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(f.Close)

	return f
}

func itoa(n int) string {
	b, _ := json.Marshal(n)

	return string(b)
}

// api returns the recorded API requests, without token requests.
func (f *fakePayPal) api() []rec {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []rec
	for _, r := range f.reqs {
		if r.Path != "/v1/oauth2/token" {
			out = append(out, r)
		}
	}

	return out
}

func (f *fakePayPal) last(t *testing.T) rec {
	t.Helper()
	all := f.api()
	if len(all) == 0 {
		t.Fatal("no API request was made")
	}

	return all[len(all)-1]
}

func fastRetry(max int) paypal.RetryPolicy {
	p := paypal.NewRetryPolicy(max)
	p.BaseDelay = time.Millisecond
	p.MaxDelay = 2 * time.Millisecond

	return p
}

func newClient(t *testing.T, f *fakePayPal, opts ...paypal.Option) *paypal.Client {
	t.Helper()
	cfg := paypal.SandboxConfig("client-id", "client-secret")
	cfg.APIURL = f.URL
	opts = append([]paypal.Option{paypal.WithRetryPolicy(fastRetry(2))}, opts...)
	client, err := paypal.New(cfg, opts...)
	if err != nil {
		t.Fatal(err)
	}

	return client
}

func ctx() context.Context { return context.Background() }

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}

	return string(b)
}

func contains(t *testing.T, got, want string) {
	t.Helper()
	if !strings.Contains(got, want) {
		t.Fatalf("%q does not contain %q", got, want)
	}
}

func equal[T comparable](t *testing.T, got, want T) {
	t.Helper()
	if got != want {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func writeFile(path, content string) error { return os.WriteFile(path, []byte(content), 0o600) }
