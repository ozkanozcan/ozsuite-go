package lighthouse_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func (e *env) http(method, target, contentType, body string) (int, *result) {
	e.t.Helper()
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	rec := httptest.NewRecorder()
	e.server.ServeHTTP(rec, req)
	data, _ := io.ReadAll(rec.Body)
	if rec.Code != http.StatusOK {
		return rec.Code, nil
	}
	if strings.HasPrefix(strings.TrimSpace(string(data)), "[") {
		return rec.Code, decode(e.t, []byte(`{"batch":`+string(data)+`}`))
	}
	return rec.Code, decode(e.t, data)
}

func TestHTTPGetAndPost(t *testing.T) {
	e := newEnv(t)
	query := url.Values{"query": {"query ($id: ID) { user(id: $id) { name } }"}, "variables": {`{"id": 1}`}}
	_, r := e.http(http.MethodGet, "/graphql?"+query.Encode(), "", "")
	r.ok().equal("data.user.name", `"Taylor"`)

	_, r = e.http(http.MethodPost, "/graphql", "application/json", `{"query":"query ($id: ID) { user(id: $id) { name } }","variables":{"id":2}}`)
	r.ok().equal("data.user.name", `"Abigail"`)

	_, r = e.http(http.MethodPost, "/graphql", "application/graphql", `{ user(id: 3) { name } }`)
	r.ok().equal("data.user.name", `"Admin"`)
}

func TestHTTPBatchAndBadBodies(t *testing.T) {
	e := newEnv(t)
	_, r := e.http(http.MethodPost, "/graphql", "application/json", `[{"query":"{ user(id: 1) { name } }"},{"query":"{ user(id: 2) { name } }"}]`)
	r.equal("batch.0.data.user.name", `"Taylor"`).equal("batch.1.data.user.name", `"Abigail"`)

	_, r = e.http(http.MethodPost, "/graphql", "application/json", `"not an operation"`)
	r.errorMessage("The request body must be a JSON GraphQL operation.")
	_, r = e.http(http.MethodPost, "/graphql", "application/json", `{"variables":{}}`)
	r.errorMessage(`GraphQL Request must include at least one of those two parameters: "query" or "queryId"`)

	if code, _ := e.http(http.MethodPut, "/graphql", "", ""); code != http.StatusMethodNotAllowed {
		t.Fatalf("PUT: %d", code)
	}
}
