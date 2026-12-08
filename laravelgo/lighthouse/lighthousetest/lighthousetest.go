// Package lighthousetest is the counterpart of Lighthouse's MakesGraphQLRequests test trait for
// Laravel Go. It sends GraphQL requests to the application of a laraveltest.Client and asserts on
// the response:
//
//	gql := lighthousetest.New(t, client)
//	gql.ActingAs(&user).GraphQL(`{ me { id } }`).
//		AssertGraphQLOK().
//		AssertData("me.id", "1")
package lighthousetest

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/ozkanozcan/ozsuite-go/laravelgo/lighthouse"
	"go.laravel.com/auth"
	"go.laravel.com/laraveltest"
	"go.laravel.com/webtest"
)

// Client sends GraphQL requests. Create it with [New]; its modifiers return copies.
type Client struct {
	t        testing.TB
	client   *laraveltest.Client
	endpoint string
}

// New returns a Client for the test application. The lighthouse package must be installed.
func New(t testing.TB, client *laraveltest.Client) *Client {
	t.Helper()
	return &Client{t: t, client: client, endpoint: lighthouse.From(client.Context()).Endpoint()}
}

// Laravel returns the underlying test client.
func (c *Client) Laravel() *laraveltest.Client { return c.client }

// Endpoint returns the path requests go to.
func (c *Client) Endpoint() string { return c.endpoint }

// WithEndpoint sends requests to another path, for example when the api group has a custom prefix.
func (c *Client) WithEndpoint(path string) *Client {
	next := *c
	next.endpoint = path
	return &next
}

// ActingAs runs requests as the user, like laraveltest's ActingAs.
func (c *Client) ActingAs[U auth.Authenticatable](user *U) *Client {
	next := *c
	next.client = c.client.ActingAs(user)
	return &next
}

// WithHeader sets a request header.
func (c *Client) WithHeader(key, value string) *Client {
	next := *c
	next.client = c.client.WithHeader(key, value)
	return &next
}

// WithToken sends a bearer token.
func (c *Client) WithToken(token string) *Client {
	next := *c
	next.client = c.client.WithToken(token)
	return &next
}

// GraphQL posts a query or mutation as JSON.
func (c *Client) GraphQL(query string) *Response {
	return c.send(map[string]any{"query": query})
}

// GraphQLWith posts a query with variables.
func (c *Client) GraphQLWith(query string, variables map[string]any) *Response {
	return c.send(map[string]any{"query": query, "variables": variables})
}

// GraphQLBatch posts several operations as one batch; the response is a JSON array.
func (c *Client) GraphQLBatch(queries ...string) *Response {
	batch := make([]map[string]any, len(queries))
	for i, query := range queries {
		batch[i] = map[string]any{"query": query}
	}
	return c.send(batch)
}

// GraphQLGet sends the query in the query string of a GET request.
func (c *Client) GraphQLGet(query string) *Response {
	c.t.Helper()
	path := c.endpoint + "?query=" + escape(query)
	return &Response{Response: c.client.GetJSON(path), t: c.t}
}

func (c *Client) send(body any) *Response {
	c.t.Helper()
	return &Response{Response: c.client.PostJSON(c.endpoint, body), t: c.t}
}

func escape(s string) string {
	var b strings.Builder
	for _, r := range []byte(s) {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_', r == '.', r == '~':
			b.WriteByte(r)
		default:
			const hex = "0123456789ABCDEF"
			b.WriteByte('%')
			b.WriteByte(hex[r>>4])
			b.WriteByte(hex[r&15])
		}
	}
	return b.String()
}

// Response is a GraphQL response. It embeds the framework's test response, so AssertOK,
// AssertJSONPath and the others work, and adds the GraphQL assertions.
type Response struct {
	*webtest.Response
	t testing.TB
}

// Data decodes the "data" member of the response into T.
func Data[T any](r *Response) T {
	r.t.Helper()
	var envelope struct {
		Data T `json:"data"`
	}
	if err := json.Unmarshal([]byte(r.Body), &envelope); err != nil {
		r.t.Fatalf("lighthousetest: the response is not a GraphQL response: %v\n%s", err, r.Body)
	}
	return envelope.Data
}

// graphQLErrors returns the "errors" of the response (of the first operation for a batch).
func (r *Response) graphQLErrors() []map[string]any {
	r.t.Helper()
	var envelope struct {
		Errors []map[string]any `json:"errors"`
	}
	body := strings.TrimSpace(r.Body)
	if strings.HasPrefix(body, "[") {
		var batch []struct {
			Errors []map[string]any `json:"errors"`
		}
		if err := json.Unmarshal([]byte(body), &batch); err != nil {
			r.t.Fatalf("lighthousetest: the response is not a GraphQL batch: %v\n%s", err, r.Body)
		}
		for _, item := range batch {
			envelope.Errors = append(envelope.Errors, item.Errors...)
		}
		return envelope.Errors
	}
	if err := json.Unmarshal([]byte(body), &envelope); err != nil {
		r.t.Fatalf("lighthousetest: the response is not a GraphQL response: %v\n%s", err, r.Body)
	}
	return envelope.Errors
}

// AssertGraphQLOK fails the test unless the response has no errors.
func (r *Response) AssertGraphQLOK() *Response {
	r.t.Helper()
	if errs := r.graphQLErrors(); len(errs) > 0 {
		r.t.Fatalf("expected no GraphQL errors, got %v\n%s", errs, r.Body)
	}
	return r
}

// AssertData fails the test unless the value at the dot path below "data" equals want (compared
// after JSON encoding, so numbers match any numeric type). AssertData("user.name", "Taylor") checks
// data.user.name.
func (r *Response) AssertData(path string, want any) *Response {
	r.t.Helper()
	r.AssertJSONPath("data."+path, want)
	return r
}

// AssertDataMissing fails the test when the dot path below "data" exists.
func (r *Response) AssertDataMissing(path string) *Response {
	r.t.Helper()
	r.AssertJSONMissingPath("data." + path)
	return r
}

// AssertDataCount fails the test unless the list at the dot path below "data" has n items.
func (r *Response) AssertDataCount(path string, n int) *Response {
	r.t.Helper()
	r.AssertJSONCount("data."+path, n)
	return r
}

// AssertGraphQLErrorMessage fails the test unless an error has exactly this message.
func (r *Response) AssertGraphQLErrorMessage(message string) *Response {
	r.t.Helper()
	errs := r.graphQLErrors()
	for _, e := range errs {
		if e["message"] == message {
			return r
		}
	}
	r.t.Fatalf("expected a GraphQL error with the message %q, got %v\n%s", message, errs, r.Body)
	return r
}

// AssertGraphQLValidationKeys fails the test unless extensions.validation of the first validation
// error has exactly these keys, in any order.
func (r *Response) AssertGraphQLValidationKeys(keys ...string) *Response {
	r.t.Helper()
	got := r.validation()
	actual := make([]string, 0, len(got))
	for key := range got {
		actual = append(actual, key)
	}
	want := slices.Clone(keys)
	slices.Sort(actual)
	slices.Sort(want)
	if !slices.Equal(actual, want) {
		r.t.Fatalf("expected the validation keys %v, got %v\n%s", want, actual, r.Body)
	}
	return r
}

// AssertGraphQLValidationError fails the test unless the validation messages of key include message.
func (r *Response) AssertGraphQLValidationError(key, message string) *Response {
	r.t.Helper()
	messages, _ := r.validation()[key].([]any)
	for _, m := range messages {
		if m == message {
			return r
		}
	}
	r.t.Fatalf("expected the validation message %q for %q, got %v\n%s", message, key, messages, r.Body)
	return r
}

// validation returns extensions.validation of the first error that has one.
func (r *Response) validation() map[string]any {
	for _, e := range r.graphQLErrors() {
		if ext, ok := e["extensions"].(map[string]any); ok {
			if v, ok := ext["validation"].(map[string]any); ok {
				return v
			}
		}
	}
	return map[string]any{}
}

// AssertOK fails the test unless the HTTP status is 200 (GraphQL answers 200 even for errors).
func (r *Response) AssertOK() *Response {
	r.t.Helper()
	r.Response.AssertOK()
	return r
}

// AssertStatus fails the test unless the HTTP status is status.
func (r *Response) AssertStatus(status int) *Response {
	r.t.Helper()
	r.Response.AssertStatus(status)
	return r
}

// AssertJSONPath fails the test unless the JSON value at the dot path equals want. Unlike
// AssertData it starts at the root, so "data.user.name" and, for a batch, "1.data.hello" work.
func (r *Response) AssertJSONPath(path string, want any) *Response {
	r.t.Helper()
	r.Response.AssertJSONPath(path, want)
	return r
}

// AssertJSONMissingPath fails the test when the dot path exists.
func (r *Response) AssertJSONMissingPath(path string) *Response {
	r.t.Helper()
	r.Response.AssertJSONMissingPath(path)
	return r
}

// AssertJSONCount fails the test unless the list at the dot path has n items.
func (r *Response) AssertJSONCount(path string, n int) *Response {
	r.t.Helper()
	r.Response.AssertJSONCount(path, n)
	return r
}
