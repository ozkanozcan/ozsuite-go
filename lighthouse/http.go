package lighthouse

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime"
	"net/http"
	"strings"
)

// maxBodyBytes limits the size of a request body.
const maxBodyBytes = 10 << 20

// ServeHTTP serves GraphQL over HTTP: GET with query, operationName and variables (JSON) in the
// query string, and POST with a JSON body that is one operation or a batch (an array of
// operations, answered with an array). A POST with Content-Type application/graphql sends the query
// as the body. Responses are JSON with status 200, like Lighthouse.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	ctx := context.WithValue(r.Context(), httpRequestKey, r)

	switch r.Method {
	case http.MethodGet:
		req, err := requestFromQuery(r)
		if err != nil {
			writeJSON(w, &Response{Errors: []*Error{{Message: err.Error()}}})
			return
		}
		writeJSON(w, s.serveOne(ctx, req))
	case http.MethodPost:
		s.servePost(ctx, w, r)
	default:
		w.Header().Set("Allow", "GET, POST")
		http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
	}
}

type httpError string

func (e httpError) Error() string { return string(e) }

const (
	errBadBody      = httpError("The request body must be a JSON GraphQL operation.")
	errMissingQuery = httpError(`GraphQL Request must include at least one of those two parameters: "query" or "queryId"`)
)

func requestFromQuery(r *http.Request) (Request, error) {
	values := r.URL.Query()
	req := Request{Query: values.Get("query"), OperationName: values.Get("operationName")}
	if raw := values.Get("variables"); raw != "" && raw != "null" {
		if err := decodeJSON([]byte(raw), &req.Variables); err != nil {
			return req, httpError("Could not parse the variables as JSON.")
		}
	}
	if raw := values.Get("extensions"); raw != "" && raw != "null" {
		_ = decodeJSON([]byte(raw), &req.Extensions)
	}
	return req, nil
}

func (s *Server) servePost(ctx context.Context, w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(io.LimitReader(r.Body, maxBodyBytes))
	if err != nil {
		writeJSON(w, &Response{Errors: []*Error{{Message: errBadBody.Error()}}})
		return
	}
	mediaType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if mediaType == "application/graphql" {
		writeJSON(w, s.serveOne(ctx, Request{Query: string(body)}))
		return
	}

	trimmed := bytes.TrimSpace(body)
	if len(trimmed) > 0 && trimmed[0] == '[' {
		var batch []json.RawMessage
		if err := decodeJSON(trimmed, &batch); err != nil {
			writeJSON(w, &Response{Errors: []*Error{{Message: errBadBody.Error()}}})
			return
		}
		out := make([]*Response, len(batch))
		for i, raw := range batch {
			out[i] = s.serveRaw(ctx, raw)
		}
		writeJSON(w, out)
		return
	}
	writeJSON(w, s.serveRaw(ctx, trimmed))
}

func (s *Server) serveRaw(ctx context.Context, raw []byte) *Response {
	var req Request
	if len(raw) == 0 || raw[0] != '{' || decodeJSON(raw, &req) != nil {
		return &Response{Errors: []*Error{{Message: errBadBody.Error()}}}
	}
	return s.serveOne(ctx, req)
}

func (s *Server) serveOne(ctx context.Context, req Request) *Response {
	if strings.TrimSpace(req.Query) == "" {
		return &Response{Errors: []*Error{{Message: errMissingQuery.Error()}}}
	}
	return s.Execute(ctx, req)
}

// decodeJSON decodes keeping numbers as json.Number, so integers stay exact.
func decodeJSON(data []byte, v any) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	return dec.Decode(v)
}

func writeJSON(w http.ResponseWriter, v any) {
	data, err := json.Marshal(v)
	if err != nil {
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}
