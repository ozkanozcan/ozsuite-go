package mollie_test

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/ozkanozcan/ozsuite-go/mollie"
)

const testKey = "test_dHar4XY7LxsDOtmnkVtjNVWXLSlXsM"

type recorded struct {
	Method string
	Path   string
	Query  string
	Body   []byte
	Header http.Header
}

type reply struct {
	status int
	body   string
	header http.Header
}

// fake answers "METHOD /path" from a table and records every request.
type fake struct {
	*httptest.Server
	mu       sync.Mutex
	routes   map[string][]reply
	requests []recorded
}

func newFake(t *testing.T) *fake {
	t.Helper()
	f := &fake{routes: map[string][]reply{}}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		f.mu.Lock()
		f.requests = append(f.requests, recorded{r.Method, r.URL.EscapedPath(), r.URL.RawQuery, raw, r.Header.Clone()})
		queue := f.routes[r.Method+" "+r.URL.EscapedPath()]
		var next reply
		switch {
		case len(queue) == 0:
			next = reply{status: 500, body: `{"status":500,"title":"unrouted","detail":"no route"}`}
		case len(queue) == 1:
			next = queue[0]
		default:
			next, f.routes[r.Method+" "+r.URL.EscapedPath()] = queue[0], queue[1:]
		}
		f.mu.Unlock()
		for k, v := range next.header {
			w.Header()[k] = v
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(next.status)
		_, _ = io.WriteString(w, next.body)
	}))
	t.Cleanup(f.Close)

	return f
}

// on registers answers for a route; several answers are used in order, the last one repeats.
func (f *fake) on(route string, status int, body any) *fake {
	var text string
	switch b := body.(type) {
	case string:
		text = b
	case nil:
	default:
		raw, _ := json.Marshal(b)
		text = string(raw)
	}
	f.mu.Lock()
	f.routes[route] = append(f.routes[route], reply{status: status, body: text})
	f.mu.Unlock()

	return f
}

func (f *fake) client(t *testing.T) *mollie.Client {
	t.Helper()
	policy := mollie.RetryPolicy{MaxRetries: 2, Strategy: mollie.Linear}
	c, err := mollie.New(mollie.Config{Key: testKey, APIURL: f.URL, Retry: &policy})
	if err != nil {
		t.Fatal(err)
	}

	return c
}

func (f *fake) last() recorded {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.requests[len(f.requests)-1]
}

func (f *fake) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()

	return len(f.requests)
}

func (f *fake) body(t *testing.T, route string) map[string]any {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	for i := len(f.requests) - 1; i >= 0; i-- {
		if f.requests[i].Method+" "+f.requests[i].Path == route {
			var out map[string]any
			_ = json.Unmarshal(f.requests[i].Body, &out)

			return out
		}
	}
	t.Fatalf("no request to %s", route)

	return nil
}

func list(name string, items ...map[string]any) map[string]any {
	return map[string]any{
		"count":     len(items),
		"_embedded": map[string]any{name: items},
		"_links":    map[string]any{"self": map[string]any{"href": "https://api.mollie.com/v2/x"}, "next": nil, "previous": nil},
	}
}

func payment(id, status string) map[string]any {
	return map[string]any{
		"resource": "payment", "id": id, "mode": "test", "status": status,
		"amount":      map[string]any{"currency": "EUR", "value": "10.00"},
		"description": "Order 12345", "method": "ideal", "sequenceType": "oneoff",
		"metadata": map[string]any{"order_id": 12345},
		"_links": map[string]any{
			"self":     map[string]any{"href": "https://api.mollie.com/v2/payments/" + id, "type": "application/hal+json"},
			"checkout": map[string]any{"href": "https://www.mollie.com/checkout/select-method/7UhSN1zuXS", "type": "text/html"},
		},
	}
}

// must returns the value or panics, which fails the test with the error.
func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}

	return v
}

func noErr(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func eq[T comparable](t *testing.T, got, want T) {
	t.Helper()
	if got != want {
		t.Errorf("got %v, want %v", got, want)
	}
}

var _ = time.Second

func jsonOf(v any) string {
	raw, _ := json.Marshal(v)

	return string(raw)
}

func jsonOfPrint(v any) string { return fmt.Sprintf("%v %+v %#v", v, v, v) }
