package openai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net"
	"net/http"
	"net/textproto"
	"net/url"
	"path"
	"strconv"
	"strings"
	"time"
)

// Version is the module version sent in the User-Agent.
const Version = "0.1.0"

const betaHeader = "assistants=v2"

// Option customizes New.
type Option func(*Client)

// WithHTTPClient replaces the default HTTP client. Its timeouts then apply
// instead of Config.Timeout and Config.ConnectTimeout.
func WithHTTPClient(h *http.Client) Option {
	return func(c *Client) {
		if h != nil {
			c.http = h
		}
	}
}

// Client is the OpenAI API client. It is safe for concurrent use.
type Client struct {
	cfg  Config
	base string
	http *http.Client
	fake *fakeState
}

// New returns a client. The error wraps ErrInvalidConfig (and ErrMissingAPIKey
// without an API key).
func New(cfg Config, opts ...Option) (*Client, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	base, _ := cfg.baseURL()

	c := &Client{cfg: cfg, base: base}
	for _, opt := range opts {
		opt(c)
	}
	if c.http == nil {
		timeout := cfg.Timeout
		if timeout <= 0 {
			timeout = 30 * time.Second
		}
		connect := cfg.ConnectTimeout
		if connect <= 0 {
			connect = 10 * time.Second
		}
		transport := http.DefaultTransport.(*http.Transport).Clone()
		transport.DialContext = (&net.Dialer{Timeout: connect, KeepAlive: 30 * time.Second}).DialContext
		c.http = &http.Client{Timeout: timeout, Transport: transport}
	}

	return c, nil
}

// Config returns the settings of the client. Treat it as read-only.
func (c *Client) Config() Config { return c.cfg }

// IsFake reports whether the client is a [NewFake] client.
func (c *Client) IsFake() bool { return c.fake != nil }

// FileUpload is a file sent in a multipart request.
type FileUpload struct {
	// Filename is the file name sent to OpenAI.
	Filename string
	// Content is the file content.
	Content []byte
	// ContentType is the MIME type; empty means it is guessed from the name.
	ContentType string
}

func (f FileUpload) mime() string {
	if f.ContentType != "" {
		return f.ContentType
	}
	switch strings.ToLower(path.Ext(f.Filename)) {
	case ".jsonl", ".json":
		return "application/json"
	case ".mp3", ".mpga":
		return "audio/mpeg"
	case ".m4a", ".mp4":
		return "audio/mp4"
	case ".webm":
		return "audio/webm"
	}
	if t := mime.TypeByExtension(strings.ToLower(path.Ext(f.Filename))); t != "" {
		return t
	}

	return "application/octet-stream"
}

type namedFile struct {
	field string
	file  FileUpload
}

type request struct {
	resource string
	method   string
	verb     string
	path     string
	query    url.Values
	json     []byte // JSON body
	fields   [][2]string
	files    []namedFile
	form     bool
	beta     bool
}

func newRequest(resource, method, verb, p string) *request {
	return &request{resource: resource, method: method, verb: verb, path: p}
}

func (r *request) withJSON(params any) (*request, error) {
	if params == nil {
		return r, nil
	}
	b, err := json.Marshal(params)
	if err != nil {
		return nil, fmt.Errorf("openai: encoding parameters: %w", err)
	}
	r.json = b

	return r, nil
}

func (r *request) streamed() *request {
	body := map[string]any{}
	if len(r.json) > 0 {
		_ = json.Unmarshal(r.json, &body)
	}
	body["stream"] = true
	r.json, _ = json.Marshal(body)

	return r
}

func (r *request) withQuery(params any) (*request, error) {
	m, err := toMap(params)
	if err != nil {
		return nil, err
	}
	r.query = url.Values{}
	for k, v := range m {
		switch v := v.(type) {
		case nil:
		case string:
			r.query.Set(k, v)
		case float64:
			r.query.Set(k, strconv.FormatFloat(v, 'f', -1, 64))
		default:
			b, _ := json.Marshal(v)
			r.query.Set(k, string(b))
		}
	}

	return r, nil
}

func (r *request) withForm(params any, files ...namedFile) (*request, error) {
	m, err := toMap(params)
	if err != nil {
		return nil, err
	}
	r.form = true
	for k, v := range m {
		switch v := v.(type) {
		case nil:
		case string:
			r.fields = append(r.fields, [2]string{k, v})
		case []any:
			for _, item := range v {
				if s, ok := item.(string); ok {
					r.fields = append(r.fields, [2]string{k + "[]", s})
				} else {
					b, _ := json.Marshal(item)
					r.fields = append(r.fields, [2]string{k + "[]", string(b)})
				}
			}
		default:
			b, _ := json.Marshal(v)
			r.fields = append(r.fields, [2]string{k, string(b)})
		}
	}
	r.files = files

	return r, nil
}

func (r *request) markBeta() *request { r.beta = true; return r }

func toMap(params any) (map[string]any, error) {
	if params == nil {
		return nil, nil
	}
	b, err := json.Marshal(params)
	if err != nil {
		return nil, fmt.Errorf("openai: encoding parameters: %w", err)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, fmt.Errorf("openai: parameters must encode to a JSON object: %w", err)
	}

	return m, nil
}

// recordedParams is what the fake records: the JSON body, the query, or the multipart fields and file names.
func (r *request) recordedParams() map[string]any {
	out := map[string]any{}
	switch {
	case r.form:
		for _, f := range r.fields {
			out[f[0]] = f[1]
		}
		for _, f := range r.files {
			out[f.field] = f.file.Filename
		}
	case len(r.json) > 0:
		_ = json.Unmarshal(r.json, &out)
	default:
		for k := range r.query {
			out[k] = r.query.Get(k)
		}
	}

	return out
}

func seg(s string) string { return url.PathEscape(s) }

// do sends the request and returns the successful response; the caller closes the body.
func (c *Client) send(ctx context.Context, r *request) (*http.Response, error) {
	for attempt := 0; ; attempt++ {
		req, err := c.build(ctx, r)
		if err != nil {
			return nil, err
		}
		resp, err := c.http.Do(req)

		var wait time.Duration
		switch {
		case err != nil:
			var uerr *url.Error
			if errors.As(err, &uerr) { // drop the URL from the error
				err = uerr.Err
			}
			if attempt >= c.cfg.MaxRetries || ctx.Err() != nil || !transient(err) {
				return nil, fmt.Errorf("openai: request failed: %w", err)
			}
			wait = c.backoff(attempt)
		case resp.StatusCode >= 200 && resp.StatusCode < 300:
			return resp, nil
		default:
			body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
			_ = resp.Body.Close()
			if attempt >= c.cfg.MaxRetries || !retryableStatus(resp.StatusCode) {
				return nil, newAPIError(resp.StatusCode, body)
			}
			wait = c.backoff(attempt)
			if s, err := strconv.ParseFloat(strings.TrimSpace(resp.Header.Get("Retry-After")), 64); err == nil && s >= 0 && s <= 60 {
				wait = time.Duration(s * float64(time.Second))
			}
		}

		select {
		case <-time.After(wait):
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}

func transient(err error) bool {
	var nerr net.Error
	if errors.As(err, &nerr) {
		return true
	}

	return errors.Is(err, io.ErrUnexpectedEOF)
}

func retryableStatus(s int) bool {
	return s == 408 || s == 409 || s == 429 || s >= 500
}

func (c *Client) backoff(attempt int) time.Duration {
	d := c.cfg.RetryDelay
	if d == 0 {
		d = 500 * time.Millisecond
	}
	if d < 0 {
		return 0
	}
	for i := 0; i < attempt && d < 8*time.Second; i++ {
		d *= 2
	}

	return min(d, 8*time.Second)
}

func (c *Client) build(ctx context.Context, r *request) (*http.Request, error) {
	var body io.Reader
	contentType := ""
	switch {
	case r.form:
		var buf bytes.Buffer
		w := multipart.NewWriter(&buf)
		for _, f := range r.fields {
			if err := w.WriteField(f[0], f[1]); err != nil {
				return nil, err
			}
		}
		for _, f := range r.files {
			h := textproto.MIMEHeader{}
			h.Set("Content-Disposition", fmt.Sprintf(`form-data; name=%q; filename=%q`, f.field, f.file.Filename))
			h.Set("Content-Type", f.file.mime())
			part, err := w.CreatePart(h)
			if err != nil {
				return nil, err
			}
			if _, err := part.Write(f.file.Content); err != nil {
				return nil, err
			}
		}
		if err := w.Close(); err != nil {
			return nil, err
		}
		body, contentType = &buf, w.FormDataContentType()
	case len(r.json) > 0:
		body, contentType = bytes.NewReader(r.json), "application/json"
	}

	u := c.base + r.path
	if len(r.query) > 0 {
		u += "?" + r.query.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, r.verb, u, body)
	if err != nil {
		return nil, fmt.Errorf("openai: building request: %w", errors.Unwrap(err))
	}
	for k, v := range c.cfg.Headers {
		req.Header.Set(k, v)
	}
	req.Header.Set("Authorization", "Bearer "+c.cfg.APIKey)
	if c.cfg.Organization != "" {
		req.Header.Set("OpenAI-Organization", c.cfg.Organization)
	}
	if c.cfg.Project != "" {
		req.Header.Set("OpenAI-Project", c.cfg.Project)
	}
	req.Header.Set("User-Agent", "ozsuite-go-openai/"+Version)
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if r.beta {
		req.Header.Set("OpenAI-Beta", betaHeader)
	}

	return req, nil
}

// call sends a request and decodes the JSON answer into T.
func call[T any](ctx context.Context, c *Client, r *request, err error) (T, error) {
	var out T
	if err != nil {
		return out, err
	}
	if c.fake != nil {
		resp, ferr := c.fake.next(r)
		if ferr != nil {
			return out, ferr
		}
		raw := resp.json
		if resp.bytes != nil && raw == nil {
			raw = resp.bytes
		}
		if raw == nil {
			return out, fmt.Errorf("%w: [%s.%s] needs a JSON response", ErrFakeShape, r.resource, r.method)
		}

		return decodeBody[T](raw)
	}
	resp, err := c.send(ctx, r)
	if err != nil {
		return out, err
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return out, fmt.Errorf("openai: reading response: %w", err)
	}

	return decodeBody[T](raw)
}

func decodeBody[T any](raw []byte) (T, error) {
	var out T
	if len(bytes.TrimSpace(raw)) == 0 {
		return out, nil
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return out, fmt.Errorf("openai: decoding response: %w", err)
	}

	return out, nil
}

// callBytes sends a request and returns the raw body.
func callBytes(ctx context.Context, c *Client, r *request, err error) ([]byte, error) {
	if err != nil {
		return nil, err
	}
	if c.fake != nil {
		resp, ferr := c.fake.next(r)
		if ferr != nil {
			return nil, ferr
		}
		switch {
		case resp.bytes != nil:
			return resp.bytes, nil
		case resp.json != nil:
			return resp.json, nil
		}

		return nil, fmt.Errorf("%w: [%s.%s] needs a raw or JSON response", ErrFakeShape, r.resource, r.method)
	}
	resp, err := c.send(ctx, r)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("openai: reading response: %w", err)
	}

	return b, nil
}

// callStream sends a request and returns the decoded server-sent events.
func callStream[T any](ctx context.Context, c *Client, r *request, err error) (*Stream[T], error) {
	if err != nil {
		return nil, err
	}
	if c.fake != nil {
		resp, ferr := c.fake.next(r)
		if ferr != nil {
			return nil, ferr
		}
		if resp.stream == nil {
			return nil, fmt.Errorf("%w: [%s.%s] needs a stream response", ErrFakeShape, r.resource, r.method)
		}

		return newSliceStream[T](resp.stream), nil
	}
	resp, err := c.send(ctx, r)
	if err != nil {
		return nil, err
	}

	return newSSEStream[T](resp.Body), nil
}
