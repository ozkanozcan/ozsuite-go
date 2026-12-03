package paypal

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	// RequestIDHeader carries the idempotency key.
	RequestIDHeader = "PayPal-Request-Id"
	// PartnerAttributionHeader carries the partner attribution id (BN code).
	PartnerAttributionHeader = "PayPal-Partner-Attribution-Id"

	// tokenExpiryMargin is how long before PayPal's expiry a token is replaced.
	tokenExpiryMargin = 60 * time.Second
	// maxResponseBytes caps what is read from a response.
	maxResponseBytes = 32 << 20
	userAgent        = "ozsuite-go-paypal/0.1"
)

// Object is a JSON object. Less common PayPal objects are returned as Objects; numbers decode as float64.
type Object = map[string]any

// Doer is the HTTP layer under the client, replaceable like the PHP package's setClient().
// *http.Client implements it, and so does paypaltest.Mock.
type Doer interface {
	Do(req *http.Request) (*http.Response, error)
}

// AccessToken is an OAuth2 access token from POST /v1/oauth2/token.
// See https://developer.paypal.com/api/rest/authentication/.
type AccessToken struct {
	// AccessToken is the bearer token. It is redacted by String, GoString and slog.
	AccessToken string `json:"access_token"`
	// TokenType is always Bearer.
	TokenType string `json:"token_type"`
	// AppID is the app id PayPal associates with the credentials.
	AppID string `json:"app_id,omitempty"`
	// ExpiresIn is the lifetime in seconds.
	ExpiresIn int64 `json:"expires_in,omitempty"`
	// Scope lists the granted scopes, space separated.
	Scope string `json:"scope,omitempty"`
	// Nonce is the response nonce.
	Nonce string `json:"nonce,omitempty"`
}

// String redacts the token.
func (t AccessToken) String() string {
	return fmt.Sprintf("AccessToken{AccessToken:<redacted> TokenType:%s AppID:%s ExpiresIn:%d}", t.TokenType, t.AppID, t.ExpiresIn)
}

// GoString redacts the token.
func (t AccessToken) GoString() string { return t.String() }

// LogValue redacts the token in slog output.
func (t AccessToken) LogValue() slog.Value { return slog.StringValue(t.String()) }

type cachedToken struct {
	token     AccessToken
	expiresAt time.Time // zero: never expires
	fetched   bool      // fetched by the client (refreshable on 401), not set by hand
}

func (c *cachedToken) fresh() bool { return c.expiresAt.IsZero() || time.Now().Before(c.expiresAt) }

// shared is the state every handle of one client shares.
type shared struct {
	config  Config
	baseURL string
	doer    Doer
	retry   RetryPolicy
	logger  *slog.Logger

	mu      sync.Mutex
	token   *cachedToken
	refresh sync.Mutex // one token fetch at a time

	certMu sync.Mutex
	certs  map[string]string
}

type header struct{ name, value string }

// Client is the PayPal REST client, the counterpart of Srmklive\PayPal\Services\PayPal. It is safe for
// concurrent use. Settings such as the currency, paging or extra headers live on the handle: the With
// methods return a new handle and leave the original unchanged, so concurrent requests never share state.
// All handles share the HTTP connection pool, the cached access token and the configuration.
type Client struct {
	sh         *shared
	currency   string
	page       int
	pageSize   int
	showTotals bool
	headers    []header
}

// Option customizes New.
type Option func(*options)

type options struct {
	doer      Doer
	retry     *RetryPolicy
	noCreds   bool
	logger    *slog.Logger
	transport http.RoundTripper
}

// WithHTTPClient uses another HTTP layer, such as an *http.Client of your own or paypaltest.Mock.
// The Timeout, ConnectTimeout and SkipTLSVerify settings only apply to the default HTTP client.
func WithHTTPClient(doer Doer) Option { return func(o *options) { o.doer = doer } }

// WithTransport sets the RoundTripper of the default HTTP client (instrumentation, proxies).
func WithTransport(rt http.RoundTripper) Option { return func(o *options) { o.transport = rt } }

// WithRetryPolicy overrides the retry policy (default: NewRetryPolicy(Config.MaxRetries)).
func WithRetryPolicy(policy RetryPolicy) Option { return func(o *options) { o.retry = &policy } }

// WithoutCredentialCheck skips the credential check, for clients that only use a token set by hand.
func WithoutCredentialCheck() Option { return func(o *options) { o.noCreds = true } }

// WithLogger logs retries at debug level. Tokens, secrets and bodies are never logged.
func WithLogger(logger *slog.Logger) Option { return func(o *options) { o.logger = logger } }

// New builds a client. It returns an error wrapping ErrConfig when the active mode has no client id or
// secret or the currency is not supported.
func New(config Config, opts ...Option) (*Client, error) {
	var o options
	for _, opt := range opts {
		opt(&o)
	}
	if !o.noCreds {
		if err := config.Validate(); err != nil {
			return nil, err
		}
	}
	currency, err := ValidateCurrency(config.Currency)
	if err != nil {
		return nil, err
	}
	config.Currency = currency
	config.PaymentAction = NormalizePaymentAction(config.PaymentAction)
	if config.Locale == "" {
		config.Locale = "en_US"
	}
	if config.Mode == "" {
		config.Mode = ModeSandbox
	}

	doer := o.doer
	if doer == nil {
		doer = newHTTPClient(config, o.transport)
	}
	retry := NewRetryPolicy(config.MaxRetries)
	if o.retry != nil {
		retry = *o.retry
	}

	return &Client{
		sh: &shared{
			config:  config,
			baseURL: config.BaseURL(),
			doer:    doer,
			retry:   retry,
			logger:  o.logger,
			certs:   map[string]string{},
		},
		currency:   currency,
		page:       1,
		pageSize:   20,
		showTotals: true,
	}, nil
}

func newHTTPClient(cfg Config, rt http.RoundTripper) *http.Client {
	if rt == nil {
		transport := http.DefaultTransport.(*http.Transport).Clone()
		connect := cfg.ConnectTimeout
		if connect <= 0 {
			connect = 10 * time.Second
		}
		transport.DialContext = (&net.Dialer{Timeout: connect, KeepAlive: 30 * time.Second}).DialContext
		if cfg.SkipTLSVerify {
			transport.TLSClientConfig = &tls.Config{InsecureSkipVerify: true} //nolint:gosec // explicitly requested by the user
		}
		rt = transport
	}

	return &http.Client{
		Transport: rt,
		Timeout:   cfg.Timeout,
		// Never follow redirects: they could carry the Authorization header to another host.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

// Config returns the configuration the client was built with.
func (c *Client) Config() Config { return c.sh.config }

// BaseURL returns the API base URL in use.
func (c *Client) BaseURL() string { return c.sh.baseURL }

// RetryPolicy returns the retry policy.
func (c *Client) RetryPolicy() RetryPolicy { return c.sh.retry }

// ----------------------------------------------------------------------------------------------------
// Handle settings (the PHP setters).
// ----------------------------------------------------------------------------------------------------

func (c *Client) clone() *Client {
	handle := *c
	handle.headers = slices.Clone(c.headers)

	return &handle
}

// Currency returns the currency the amount helpers use (getCurrency()).
func (c *Client) Currency() string { return c.currency }

// WithCurrency returns a handle using another currency (setCurrency()). It wraps ErrConfig for an unsupported code.
func (c *Client) WithCurrency(currency string) (*Client, error) {
	code, err := ValidateCurrency(currency)
	if err != nil {
		return nil, err
	}
	handle := c.clone()
	handle.currency = code

	return handle, nil
}

// WithPageSize returns a handle with another page size for list calls (setPageSize()).
func (c *Client) WithPageSize(size int) *Client {
	handle := c.clone()
	handle.pageSize = max(size, 1)

	return handle
}

// WithPage returns a handle with another page for list calls (setCurrentPage()).
func (c *Client) WithPage(page int) *Client {
	handle := c.clone()
	handle.page = max(page, 1)

	return handle
}

// WithTotals returns a handle that asks list calls for totals or not (showTotals()).
func (c *Client) WithTotals(totals bool) *Client {
	handle := c.clone()
	handle.showTotals = totals

	return handle
}

// PageSize returns the page size for list calls.
func (c *Client) PageSize() int { return c.pageSize }

// Page returns the page for list calls.
func (c *Client) Page() int { return c.page }

// WithHeader returns a handle that sends an extra header with every request (setRequestHeader()).
// Setting a header again replaces its value.
func (c *Client) WithHeader(name, value string) *Client {
	handle := c.clone()
	handle.headers = slices.DeleteFunc(handle.headers, func(h header) bool { return strings.EqualFold(h.name, name) })
	handle.headers = append(handle.headers, header{name, value})

	return handle
}

// WithHeaders returns a handle with several extra headers (setRequestHeaders()).
func (c *Client) WithHeaders(headers map[string]string) *Client {
	handle := c
	for _, name := range sortedKeys(headers) {
		handle = handle.WithHeader(name, headers[name])
	}

	return handle
}

// RequestHeader returns an extra header of this handle (getRequestHeader()), or "".
func (c *Client) RequestHeader(name string) string {
	for _, h := range c.headers {
		if strings.EqualFold(h.name, name) {
			return h.value
		}
	}

	return ""
}

// WithPartnerAttributionID returns a handle sending PayPal-Partner-Attribution-Id (the BN code)
// with every request (setPartnerAttributionId()).
func (c *Client) WithPartnerAttributionID(id string) *Client {
	return c.WithHeader(PartnerAttributionHeader, id)
}

// WithIdempotencyKey returns a handle sending a PayPal-Request-Id idempotency key (withIdempotencyKey()).
// An empty key generates a UUID v4. PayPal deduplicates requests with the same key, which also makes POST
// and PATCH safe to retry. Use the returned handle for one logical call: every call through it sends the same key.
func (c *Client) WithIdempotencyKey(key string) *Client {
	if key == "" {
		key = GenerateIdempotencyKey()
	}

	return c.WithHeader(RequestIDHeader, key)
}

// HasIdempotencyKey reports whether this handle carries an idempotency key.
func (c *Client) HasIdempotencyKey() bool { return c.RequestHeader(RequestIDHeader) != "" }

// GenerateIdempotencyKey returns a random UUID v4 for PayPal-Request-Id.
func GenerateIdempotencyKey() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic("paypal: no randomness available: " + err.Error()) // crypto/rand does not fail on supported platforms
	}
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80

	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}

// withKey returns the handle itself when it has an idempotency key, else one with a fresh key.
func (c *Client) withKey() *Client {
	if c.HasIdempotencyKey() {
		return c
	}

	return c.WithIdempotencyKey("")
}

// ----------------------------------------------------------------------------------------------------
// Access tokens.
// ----------------------------------------------------------------------------------------------------

// GetAccessToken requests a new access token and caches it (getAccessToken()). Calls made through the
// client fetch and refresh tokens on their own; call this only to read the token or warm the cache.
// It returns an *APIError when PayPal refuses the credentials (invalid_client).
func (c *Client) GetAccessToken(ctx context.Context) (AccessToken, error) {
	c.sh.refresh.Lock()
	defer c.sh.refresh.Unlock()

	return c.fetchToken(ctx)
}

func (c *Client) fetchToken(ctx context.Context) (AccessToken, error) {
	var token AccessToken
	if err := c.oauth(ctx, []kv{{"grant_type", "client_credentials"}}, &token); err != nil {
		return AccessToken{}, err
	}
	if token.AccessToken == "" {
		return AccessToken{}, decodeErrorf("access token: the answer has no access_token")
	}
	if token.TokenType == "" {
		token.TokenType = "Bearer"
	}
	if token.AppID == "" {
		token.AppID = c.sh.config.Credentials().AppID
	}
	cached := &cachedToken{token: token, fetched: true}
	if token.ExpiresIn > 0 {
		cached.expiresAt = time.Now().Add(max(time.Duration(token.ExpiresIn)*time.Second-tokenExpiryMargin, 0))
	}
	c.sh.mu.Lock()
	c.sh.token = cached
	c.sh.mu.Unlock()

	return token, nil
}

// SetAccessToken uses a token obtained elsewhere (setAccessToken()). It is never refreshed automatically.
func (c *Client) SetAccessToken(accessToken, tokenType string) {
	if tokenType == "" {
		tokenType = "Bearer"
	}
	c.sh.mu.Lock()
	c.sh.token = &cachedToken{token: AccessToken{AccessToken: accessToken, TokenType: tokenType}}
	c.sh.mu.Unlock()
}

// ForgetAccessToken forgets the cached token, so the next call fetches a new one.
func (c *Client) ForgetAccessToken() {
	c.sh.mu.Lock()
	c.sh.token = nil
	c.sh.mu.Unlock()
}

// CachedAccessToken returns the cached token, fresh or not.
func (c *Client) CachedAccessToken() (AccessToken, bool) {
	c.sh.mu.Lock()
	defer c.sh.mu.Unlock()
	if c.sh.token == nil {
		return AccessToken{}, false
	}

	return c.sh.token.token, true
}

// AppID returns the app id: from the last token answer, else from the configuration.
func (c *Client) AppID() string {
	if token, ok := c.CachedAccessToken(); ok && token.AppID != "" {
		return token.AppID
	}

	return c.sh.config.Credentials().AppID
}

func (c *Client) cachedFresh() *cachedToken {
	c.sh.mu.Lock()
	defer c.sh.mu.Unlock()
	if c.sh.token == nil || !c.sh.token.fresh() {
		return nil
	}
	copied := *c.sh.token

	return &copied
}

// authorization returns a valid Authorization header value and whether the token was fetched by the client.
func (c *Client) authorization(ctx context.Context) (string, bool, error) {
	if cached := c.cachedFresh(); cached != nil {
		return cached.token.TokenType + " " + cached.token.AccessToken, cached.fetched, nil
	}
	c.sh.refresh.Lock()
	defer c.sh.refresh.Unlock()
	// Another goroutine may have refreshed while this one waited.
	if cached := c.cachedFresh(); cached != nil {
		return cached.token.TokenType + " " + cached.token.AccessToken, cached.fetched, nil
	}
	token, err := c.fetchToken(ctx)
	if err != nil {
		return "", false, err
	}

	return token.TokenType + " " + token.AccessToken, true, nil
}

// oauth sends POST /v1/oauth2/token with Basic auth and the given form fields.
func (c *Client) oauth(ctx context.Context, form []kv, out any) error {
	req := &request{method: http.MethodPost, path: "v1/oauth2/token", basic: true}
	req.form(form)

	return c.do(ctx, req, out)
}

// ----------------------------------------------------------------------------------------------------
// Request plumbing.
// ----------------------------------------------------------------------------------------------------

type kv struct{ key, value string }

type request struct {
	method      string
	path        string // like v2/checkout/orders, or an absolute URL
	query       []kv
	body        []byte
	contentType string
	headers     []header
	basic       bool
}

func newRequest(method, path string) *request { return &request{method: method, path: path} }

func (r *request) q(key, value string) *request {
	r.query = append(r.query, kv{key, value})

	return r
}

func (r *request) qOpt(key, value string) *request {
	if value != "" {
		r.q(key, value)
	}

	return r
}

func (r *request) qInt(key string, value int) *request { return r.q(key, strconv.Itoa(value)) }

func (r *request) qBool(key string, value bool) *request { return r.q(key, strconv.FormatBool(value)) }

func (r *request) header(name, value string) *request {
	r.headers = append(r.headers, header{name, value})

	return r
}

// json attaches a JSON body.
func (r *request) json(body any) (*request, error) {
	raw, err := json.Marshal(body)
	if err != nil {
		return nil, invalidf("%v", err)
	}
	r.body, r.contentType = raw, "application/json"

	return r, nil
}

// emptyObject attaches {} for endpoints that require a body.
func (r *request) emptyObject() *request {
	r.body, r.contentType = []byte("{}"), "application/json"

	return r
}

func (r *request) form(pairs []kv) {
	r.body, r.contentType = []byte(encodeForm(pairs)), "application/x-www-form-urlencoded"
}

type response struct {
	status int
	header http.Header
	body   []byte
}

func (c *Client) url(req *request) string {
	target := req.path
	if !strings.HasPrefix(target, "http://") && !strings.HasPrefix(target, "https://") {
		target = c.sh.baseURL + "/" + strings.TrimLeft(target, "/")
	}
	if len(req.query) > 0 {
		sep := "?"
		if strings.Contains(target, "?") {
			sep = "&"
		}
		target += sep + encodeForm(req.query)
	}

	return target
}

func (c *Client) build(ctx context.Context, req *request) (*http.Request, bool, error) {
	httpReq, err := http.NewRequestWithContext(ctx, req.method, c.url(req), bytes.NewReader(req.body))
	if err != nil {
		return nil, false, invalidf("%v", err)
	}
	if len(req.body) == 0 {
		httpReq.Body, httpReq.ContentLength = http.NoBody, 0
	}
	httpReq.Header.Set("Accept", "application/json")
	httpReq.Header.Set("Accept-Language", c.sh.config.Locale)
	httpReq.Header.Set("User-Agent", userAgent)
	if req.contentType != "" {
		httpReq.Header.Set("Content-Type", req.contentType)
	}

	refreshable := false
	if req.basic {
		creds := c.sh.config.Credentials()
		httpReq.Header.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte(creds.ClientID+":"+creds.ClientSecret)))
	} else {
		value, fetched, err := c.authorization(ctx)
		if err != nil {
			return nil, false, err
		}
		refreshable = fetched
		httpReq.Header.Set("Authorization", value)
	}
	for _, h := range c.headers {
		httpReq.Header.Set(h.name, h.value)
	}
	for _, h := range req.headers {
		httpReq.Header.Set(h.name, h.value)
	}

	return httpReq, refreshable, nil
}

func classify(err error) *TransportError {
	var te *TransportError
	if errors.As(err, &te) {
		return te
	}
	kind := TransportOther
	var op *net.OpError
	switch {
	case errors.As(err, &op) && op.Op == "dial":
		kind = TransportConnect
	case errors.Is(err, context.DeadlineExceeded), os.IsTimeout(err):
		kind = TransportTimeout
	default:
		var ne net.Error
		if errors.As(err, &ne) && ne.Timeout() {
			kind = TransportTimeout
		}
	}

	return &TransportError{Kind: kind, Err: stripURL(err)}
}

// stripURL keeps the request URL (which may carry ids) out of the error text.
func stripURL(err error) error {
	var ue *url.Error
	if errors.As(err, &ue) && ue.Err != nil {
		return ue.Err
	}

	return err
}

func sleep(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err()
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// send sends one HTTP request through the doer and reads the whole answer.
func (c *Client) send(httpReq *http.Request) (*response, error) {
	resp, err := c.sh.doer.Do(httpReq)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return nil, err
	}

	return &response{status: resp.StatusCode, header: resp.Header, body: body}, nil
}

// execute sends a request with authentication, retries and error mapping.
func (c *Client) execute(ctx context.Context, req *request) (*response, error) {
	hasID := c.RequestHeader(RequestIDHeader) != ""
	for _, h := range req.headers {
		hasID = hasID || strings.EqualFold(h.name, RequestIDHeader)
	}
	safe := IsSafeToRetry(req.method, hasID, "/"+strings.TrimLeft(req.path, "/"))
	policy := c.sh.retry
	retries, refreshed := 0, false

	for {
		httpReq, refreshable, err := c.build(ctx, req)
		if err != nil {
			return nil, err
		}
		resp, err := c.send(httpReq)
		if err != nil {
			if ctx.Err() != nil {
				return nil, &TransportError{Kind: TransportOther, Err: ctx.Err()}
			}
			terr := classify(err)
			delay, again := policy.AfterError(retries, safe, terr.Kind)
			if !again {
				return nil, terr
			}
			c.debug("retrying after a transport error", retries, delay)
			if err := sleep(ctx, delay); err != nil {
				return nil, &TransportError{Kind: TransportOther, Err: err}
			}
			retries++

			continue
		}
		if resp.status < 400 {
			return resp, nil
		}
		// An expired or revoked token: fetch a new one once and resend.
		if resp.status == http.StatusUnauthorized && !req.basic && refreshable && !refreshed {
			refreshed = true
			c.ForgetAccessToken()

			continue
		}
		delay, again := policy.AfterStatus(retries, safe, resp.status, resp.header.Get("Retry-After"))
		if !again {
			return nil, newAPIError(resp.status, resp.body, resp.header.Get("Paypal-Debug-Id"))
		}
		c.debug("retrying after status "+strconv.Itoa(resp.status), retries, delay)
		if err := sleep(ctx, delay); err != nil {
			return nil, &TransportError{Kind: TransportOther, Err: err}
		}
		retries++
	}
}

func (c *Client) debug(msg string, retries int, delay time.Duration) {
	if c.sh.logger != nil {
		c.sh.logger.Debug("[PayPal] "+msg, "retries", retries, "delay", delay)
	}
}

// do sends a request and decodes the JSON answer into out (an empty body decodes as {}). out may be nil.
func (c *Client) do(ctx context.Context, req *request, out any) error {
	resp, err := c.execute(ctx, req)
	if err != nil {
		return err
	}

	return decodeBody(resp.body, out)
}

func decodeBody(body []byte, out any) error {
	if out == nil {
		return nil
	}
	if len(bytes.TrimSpace(body)) == 0 {
		body = []byte("{}")
	}
	if err := json.Unmarshal(body, out); err != nil {
		return decodeErrorf("%v", err)
	}
	if holder, ok := out.(interface{ setRaw([]byte) }); ok {
		holder.setRaw(bytes.Clone(body))
	}

	return nil
}

// Request sends any request to the PayPal API and decodes the JSON answer into out (which may be nil),
// for endpoints this package does not wrap. path is relative to the base URL, such as "v1/billing/subscriptions".
// body is marshaled as JSON and may be nil.
func (c *Client) Request(ctx context.Context, method, path string, body, out any) error {
	req := newRequest(strings.ToUpper(method), path)
	if body != nil {
		var err error
		if req, err = req.json(body); err != nil {
			return err
		}
	}

	return c.do(ctx, req, out)
}

// SendRaw is Request with an Object answer (the PHP verifyRequest-style escape hatch).
func (c *Client) SendRaw(ctx context.Context, method, path string, body any) (Object, error) {
	var out Object
	err := c.Request(ctx, method, path, body, &out)

	return out, err
}

// obj sends a request and returns the answer as an Object.
func (c *Client) obj(ctx context.Context, req *request) (Object, error) {
	var out Object
	err := c.do(ctx, req, &out)

	return out, err
}

// unit sends a request and discards the answer (204 No Content endpoints).
func (c *Client) unit(ctx context.Context, req *request) error {
	_, err := c.execute(ctx, req)

	return err
}

// paged adds the paging query parameters (page, page_size, total_required). A positive maxPageSize clamps the size.
func (c *Client) paged(req *request, maxPageSize int) *request {
	size := c.pageSize
	if maxPageSize > 0 {
		size = min(max(size, 1), maxPageSize)
	}

	return req.qInt("page", c.page).qInt("page_size", size).qBool("total_required", c.showTotals)
}

// money formats a decimal string for the handle's currency.
func (c *Client) money(amount string) (Money, error) { return NewMoney(amount, c.currency) }

// ----------------------------------------------------------------------------------------------------
// Encoding helpers.
// ----------------------------------------------------------------------------------------------------

// encode percent-encodes everything except RFC 3986 unreserved characters (PHP rawurlencode).
func encode(text string) string {
	const hex = "0123456789ABCDEF"
	var b strings.Builder
	for i := 0; i < len(text); i++ {
		ch := text[i]
		switch {
		case ch >= 'a' && ch <= 'z', ch >= 'A' && ch <= 'Z', ch >= '0' && ch <= '9', ch == '-', ch == '_', ch == '.', ch == '~':
			b.WriteByte(ch)
		default:
			b.WriteByte('%')
			b.WriteByte(hex[ch>>4])
			b.WriteByte(hex[ch&15])
		}
	}

	return b.String()
}

func encodeForm(pairs []kv) string {
	parts := make([]string, len(pairs))
	for i, p := range pairs {
		parts[i] = encode(p.key) + "=" + encode(p.value)
	}

	return strings.Join(parts, "&")
}

// seg encodes a path segment (an id).
func seg(id string) string { return encode(id) }

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)

	return keys
}

// Query is a set of query-string filters for list calls, sent in key order.
type Query map[string]string

func (q Query) apply(req *request) *request {
	for _, key := range sortedKeys(q) {
		req.q(key, q[key])
	}

	return req
}

// Resource is embedded in the typed responses. Raw returns the complete JSON PayPal sent, including
// the fields the type does not model.
type Resource struct{ raw []byte }

func (r *Resource) setRaw(raw []byte) { r.raw = raw }

// Raw returns the response body.
func (r Resource) Raw() []byte { return r.raw }

// Field decodes one field of the response that the type does not model (for example "payment_source").
func (r Resource) Field(name string, dst any) error {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(r.raw, &fields); err != nil {
		return decodeErrorf("%v", err)
	}
	value, ok := fields[name]
	if !ok {
		return decodeErrorf("no field %q", name)
	}
	if err := json.Unmarshal(value, dst); err != nil {
		return decodeErrorf("%v", err)
	}

	return nil
}

func marshalJSON(v any) ([]byte, error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return nil, invalidf("%v", err)
	}

	return raw, nil
}
