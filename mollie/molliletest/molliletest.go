// Package molliletest is a mock HTTP layer for the mollie client, the counterpart of the PHP
// Mollie::fake (MockMollieClient): queue responses, get a ready client, and assert on the recorded
// requests. Nothing here touches the network.
//
//	mock := molliletest.New()
//	mock.AddResponse(map[string]any{"resource": "payment", "id": "tr_7UhSN1zuXS", "status": "paid"}, 200)
//
//	client, _ := mock.Client()
//	payment, _ := client.GetPayment(ctx, "tr_7UhSN1zuXS")
//
//	mock.AssertSent(t, "GET", "/v2/payments/tr_7UhSN1zuXS")
package molliletest

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"sync"
	"testing"

	"github.com/ozkanozcan/ozsuite-go/mollie"
)

// Request is a request the mock received.
type Request struct {
	Method string
	URL    *url.URL
	Header http.Header
	Body   []byte
}

// Path returns the URL path, such as "/v2/checkout/orders".
func (r Request) Path() string { return r.URL.Path }

// Query returns the query parameters.
func (r Request) Query() url.Values { return r.URL.Query() }

// JSON decodes the body into dst.
func (r Request) JSON(dst any) error { return json.Unmarshal(r.Body, dst) }

type queued struct {
	status int
	header http.Header
	body   []byte
	err    error
}

// Mock records requests and answers them from a queue. It implements mollie.Doer and is safe for concurrent use.
type Mock struct {
	mu      sync.Mutex
	queue   []queued
	history []Request
}

// New returns an empty mock.
func New() *Mock { return &Mock{} }

// AddResponse queues a JSON answer. body is marshaled (a string or []byte is sent as it is).
func (m *Mock) AddResponse(body any, status int) *Mock {
	var raw []byte
	switch b := body.(type) {
	case string:
		raw = []byte(b)
	case []byte:
		raw = b
	default:
		encoded, err := json.Marshal(body)
		if err != nil {
			panic("molliletest: cannot encode the response: " + err.Error())
		}
		raw = encoded
	}

	return m.push(queued{status: status, header: http.Header{"Content-Type": {"application/json"}}, body: raw})
}

// AddEmptyResponse queues an answer with no body, such as 204.
func (m *Mock) AddEmptyResponse(status int) *Mock { return m.push(queued{status: status}) }

// AddRawResponse queues an answer with the given headers and body.
func (m *Mock) AddRawResponse(status int, header http.Header, body string) *Mock {
	return m.push(queued{status: status, header: header, body: []byte(body)})
}

// AddError queues a transport failure. Use a *mollie.TransportError to pick its kind.
func (m *Mock) AddError(err error) *Mock { return m.push(queued{err: err}) }

func (m *Mock) push(q queued) *Mock {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.queue = append(m.queue, q)

	return m
}

// Do implements mollie.Doer.
func (m *Mock) Do(req *http.Request) (*http.Response, error) {
	var body []byte
	if req.Body != nil {
		body, _ = io.ReadAll(req.Body)
		_ = req.Body.Close()
	}
	m.mu.Lock()
	m.history = append(m.history, Request{Method: req.Method, URL: req.URL, Header: req.Header.Clone(), Body: body})
	if len(m.queue) == 0 {
		m.mu.Unlock()

		return nil, errors.New("molliletest: no more queued responses")
	}
	next := m.queue[0]
	m.queue = m.queue[1:]
	m.mu.Unlock()

	if next.err != nil {
		return nil, next.err
	}
	header := next.header
	if header == nil {
		header = http.Header{}
	}

	return &http.Response{
		StatusCode: next.status,
		Status:     http.StatusText(next.status),
		Header:     header,
		Body:       io.NopCloser(bytes.NewReader(next.body)),
		Request:    req,
	}, nil
}

// Requests returns every request received so far.
func (m *Mock) Requests() []Request {
	m.mu.Lock()
	defer m.mu.Unlock()

	return append([]Request(nil), m.history...)
}

// LastRequest returns the latest request, or nil.
func (m *Mock) LastRequest() *Request {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.history) == 0 {
		return nil
	}
	last := m.history[len(m.history)-1]

	return &last
}

// RequestCount returns how many requests were received.
func (m *Mock) RequestCount() int {
	m.mu.Lock()
	defer m.mu.Unlock()

	return len(m.history)
}

// Remaining returns how many queued answers have not been used.
func (m *Mock) Remaining() int {
	m.mu.Lock()
	defer m.mu.Unlock()

	return len(m.queue)
}

// Client returns a client that sends its requests to the mock with a fake test key and never retries.
func (m *Mock) Client() (*mollie.Client, error) {
	return m.ClientWithConfig(mollie.NewConfig("test_mockmockmockmockmockmockmockmock"))
}

// ClientWithConfig is Client with your own configuration.
func (m *Mock) ClientWithConfig(config mollie.Config) (*mollie.Client, error) {
	policy := mollie.NoRetry()
	config.Retry = &policy

	return mollie.New(config, mollie.WithHTTPClient(m))
}

// AssertSent fails the test when no request with this method and path was received.
func (m *Mock) AssertSent(t testing.TB, method, path string) {
	t.Helper()
	for _, r := range m.Requests() {
		if r.Method == method && r.Path() == path {
			return
		}
	}
	t.Errorf("molliletest: expected a %s request to %s, received %d other request(s)", method, path, m.RequestCount())
}

// AssertSentCount fails the test when the number of requests differs.
func (m *Mock) AssertSentCount(t testing.TB, count int) {
	t.Helper()
	if got := m.RequestCount(); got != count {
		t.Errorf("molliletest: %d request(s) received, want %d", got, count)
	}
}
