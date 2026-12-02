package twilio_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"testing"

	"github.com/ozkanozcan/ozsuite-go/twilio"
)

const (
	accountSID = "ACaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	authToken  = "test-auth-token"
	// tokenAuth is base64(accountSID + ":" + authToken).
	tokenAuth = "Basic QUNhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYTp0ZXN0LWF1dGgtdG9rZW4="
	// keyAuth is base64("SKbbbb:key-secret").
	keyAuth = "Basic U0tiYmJiOmtleS1zZWNyZXQ="
)

type recorded struct {
	Method string
	Path   string
	Header http.Header
	Form   url.Values
}

// fake is an httptest Twilio server that records requests and answers with a fixed status and body.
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
		form, _ := url.ParseQuery(string(raw))

		f.mu.Lock()
		f.requests = append(f.requests, recorded{Method: r.Method, Path: r.URL.Path, Header: r.Header.Clone(), Form: form})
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

func newClient(t *testing.T, f *fake, mutate ...func(*twilio.Config)) *twilio.Client {
	t.Helper()

	cfg := twilio.Config{AccountSID: accountSID, AuthToken: authToken, From: "+15550001111"}
	for _, m := range mutate {
		m(&cfg)
	}
	client, err := twilio.New(cfg, twilio.WithBaseURL(f.URL))
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	return client
}

func ptr[T any](v T) *T { return &v }
