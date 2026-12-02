package sendgrid_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/ozkanozcan/ozsuite-go/sendgrid"
)

const testKey = "SG.test-key"

type recorded struct {
	Method string
	Path   string
	Header http.Header
	Body   map[string]any
}

// fake is an httptest SendGrid server that records requests and answers with a fixed status and body.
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

		w.Header().Set("X-Message-Id", "msg-123")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, response)
	}))
	t.Cleanup(f.Close)

	return f
}

func (f *fake) all() []recorded {
	f.mu.Lock()
	defer f.mu.Unlock()

	return append([]recorded(nil), f.requests...)
}

func newClient(t *testing.T, f *fake) *sendgrid.Client {
	t.Helper()

	client, err := sendgrid.New(sendgrid.Config{APIKey: testKey}, sendgrid.WithBaseURL(f.URL))
	if err != nil {
		t.Fatal(err)
	}

	return client
}

func basicMail() sendgrid.Mail {
	return sendgrid.Mail{
		From:    sendgrid.Address{Email: "billing@acme.test", Name: "Acme"},
		To:      []sendgrid.Address{{Email: "taylor@example.com", Name: "Taylor"}},
		Subject: "Hello",
		Text:    "Hi",
	}
}

func payload(t *testing.T, m sendgrid.Mail) map[string]any {
	t.Helper()

	raw, err := m.Payload()
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}

	return out
}
