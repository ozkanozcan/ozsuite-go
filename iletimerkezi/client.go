// Package iletimerkezi is a client for the İleti Merkezi SMS JSON API.
//
// It sends single, 1:N and N:N messages, cancels scheduled orders and queries
// the balance and the approved senders. It depends only on the standard
// library. Typical use:
//
//	client, err := iletimerkezi.New(iletimerkezi.Config{Key: "...", Hash: "...", Sender: "MYBRAND"})
//	receipt, err := client.Send(ctx, iletimerkezi.Message{To: "0532 123 45 67", Text: "Merhaba"})
//
// İleti Merkezi refusals are returned as *APIError; local problems wrap
// exported sentinel errors. Both report Permanent() for retry decisions.
package iletimerkezi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const maxResponseBytes = 1 << 20

// Client talks to the İleti Merkezi JSON API. It is safe for concurrent use.
type Client struct {
	cfg     Config
	baseURL string
	http    *http.Client
	logger  *slog.Logger
}

// Option customizes a Client.
type Option func(*Client)

// WithHTTPClient sets the HTTP client. Config.Timeout, ConnectTimeout and
// Proxy then have no effect.
func WithHTTPClient(c *http.Client) Option {
	return func(client *Client) { client.http = c }
}

// WithBaseURL overrides the API base URL (DefaultBaseURL), for proxies and tests.
func WithBaseURL(baseURL string) Option {
	return func(client *Client) { client.baseURL = baseURL }
}

// WithLogger makes the client log one debug line per send. Message texts,
// numbers and the credentials are never logged.
func WithLogger(l *slog.Logger) Option {
	return func(client *Client) { client.logger = l }
}

// New builds a client. A bad config or option returns an error wrapping ErrInvalidConfig.
func New(cfg Config, opts ...Option) (*Client, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	if cfg.IYSList == "" {
		cfg.IYSList = IYSIndividual
	}

	c := &Client{cfg: cfg, baseURL: DefaultBaseURL}
	for _, opt := range opts {
		opt(c)
	}

	c.baseURL = strings.TrimRight(c.baseURL, "/")
	if u, err := url.Parse(c.baseURL); err != nil || u.Scheme == "" || u.Host == "" {
		return nil, fmt.Errorf("%w: invalid base URL %q", ErrInvalidConfig, c.baseURL)
	}

	if c.http == nil {
		c.http = newHTTPClient(cfg)
	}

	return c, nil
}

func newHTTPClient(cfg Config) *http.Client {
	timeout, connect := cfg.Timeout, cfg.ConnectTimeout
	if timeout == 0 {
		timeout = 30 * time.Second
	}
	if connect == 0 {
		connect = 10 * time.Second
	}

	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.DialContext = (&net.Dialer{Timeout: connect, KeepAlive: 30 * time.Second}).DialContext
	if cfg.Proxy != "" {
		// Validated in Config.Validate.
		proxy, _ := url.Parse(cfg.Proxy)
		transport.Proxy = http.ProxyURL(proxy)
	}

	return &http.Client{Timeout: timeout, Transport: transport}
}

// Config returns the settings the client was built with.
func (c *Client) Config() Config { return c.cfg }

// SendReceipt is İleti Merkezi's answer to an accepted send request.
type SendReceipt struct {
	// Code is the status code, "200" on success.
	Code string `json:"code"`
	// Message is İleti Merkezi's status message, possibly empty.
	Message string `json:"message,omitempty"`
	// OrderID identifies the order, for cancelling a scheduled send or querying reports.
	OrderID string `json:"order_id,omitempty"`
	// Recipients is how many recipient numbers were submitted.
	Recipients int `json:"recipients"`
}

// Send sends msg to msg.To.
func (c *Client) Send(ctx context.Context, msg Message) (*SendReceipt, error) {
	if strings.TrimSpace(msg.To) == "" {
		return nil, ErrMissingRecipient
	}

	return c.SendMany(ctx, []string{msg.To}, msg)
}

// SendMany sends msg.Text to every number in one order (1:N). msg.To is
// ignored. One invalid number fails the whole call before İleti Merkezi is contacted.
func (c *Client) SendMany(ctx context.Context, numbers []string, msg Message) (*SendReceipt, error) {
	if err := msg.Validate(); err != nil {
		return nil, err
	}

	entries := make([]Entry, len(numbers))
	for i, number := range numbers {
		entries[i] = Entry{To: number, Text: msg.Text}
	}

	return c.SendBulk(ctx, entries, msg.Options)
}

// SendBulk sends a different text to each recipient in one order (N:N).
// Numbers that share a text are grouped into one message entry, so the
// request stays small. The options apply to the whole order.
func (c *Client) SendBulk(ctx context.Context, entries []Entry, opts Options) (*SendReceipt, error) {
	if len(entries) == 0 {
		return nil, ErrNothingToSend
	}
	if err := opts.validate(); err != nil {
		return nil, err
	}

	type group struct {
		text    string
		numbers []string
	}
	var groups []*group
	byText := map[string]*group{}

	for _, e := range entries {
		if strings.TrimSpace(e.Text) == "" {
			return nil, ErrEmptyMessage
		}
		number, err := NormalizePhone(e.To)
		if err != nil {
			return nil, err
		}
		g, ok := byText[e.Text]
		if !ok {
			g = &group{text: e.Text}
			byText[e.Text] = g
			groups = append(groups, g)
		}
		g.numbers = append(g.numbers, number)
	}

	sender := strings.TrimSpace(first(opts.Sender, c.cfg.Sender))
	if sender == "" {
		return nil, ErrMissingSender
	}

	messages := make([]any, len(groups))
	for i, g := range groups {
		messages[i] = map[string]any{"text": g.text, "receipents": map[string]any{"number": g.numbers}}
	}
	var message any = messages
	if len(messages) == 1 {
		message = messages[0]
	}

	sendDateTime := []string{}
	if !opts.SendAt.IsZero() {
		sendDateTime = append(sendDateTime, formatDate(opts.SendAt))
	}

	iys := !c.cfg.DisableIYS
	if opts.IYS != nil {
		iys = *opts.IYS
	}
	iysList := opts.IYSList
	if iysList == "" {
		iysList = c.cfg.IYSList
	}
	if parsed, err := ParseIYSList(string(iysList)); err == nil {
		iysList = parsed
	}

	order := map[string]any{
		"sender":       sender,
		"sendDateTime": sendDateTime,
		"iys":          map[bool]string{true: "1", false: "0"}[iys],
		"iysList":      string(iysList),
		"message":      message,
	}

	c.debug(ctx, "sending SMS", "sender", sender, "recipients", len(entries))

	resp, err := c.post(ctx, "/v1/send-sms/json", "order", order)
	if err != nil {
		return nil, err
	}

	return &SendReceipt{
		Code:       resp.code,
		Message:    resp.message,
		OrderID:    resp.scalarAt("response", "order", "id"),
		Recipients: len(entries),
	}, nil
}

// Cancel cancels a scheduled order by its id. Orders that already started
// cannot be cancelled: an unknown or started order is an *APIError with code
// "455", an order whose send date has not arrived is code "456".
func (c *Client) Cancel(ctx context.Context, orderID string) error {
	_, err := c.post(ctx, "/v1/cancel-order/json", "order", map[string]any{"id": orderID})

	return err
}

// Balance is the account balance.
type Balance struct {
	// Amount is the TL balance, for accounts that work with money credit.
	Amount float64 `json:"amount"`
	// SMS is the SMS balance, for accounts that work with SMS credit.
	SMS int64 `json:"sms"`
}

// Balance queries the account balance.
func (c *Client) Balance(ctx context.Context) (*Balance, error) {
	resp, err := c.post(ctx, "/v1/get-balance/json", "", nil)
	if err != nil {
		return nil, err
	}

	amount, _ := amountOf(resp.at("response", "balance", "amount"))
	sms, _ := amountOf(resp.at("response", "balance", "sms"))

	return &Balance{Amount: amount, SMS: int64(sms)}, nil
}

// Senders lists the approved sender names of the account.
func (c *Client) Senders(ctx context.Context) ([]string, error) {
	resp, err := c.post(ctx, "/v1/get-sender/json", "", nil)
	if err != nil {
		return nil, err
	}

	senders := []string{}
	switch v := resp.at("response", "senders", "sender").(type) {
	case []any:
		for _, item := range v {
			if s, ok := scalar(item); ok {
				senders = append(senders, s)
			}
		}
	case nil:
	default:
		if s, ok := scalar(v); ok {
			senders = append(senders, s)
		}
	}

	return senders, nil
}

func (c *Client) debug(ctx context.Context, msg string, args ...any) {
	if c.logger != nil {
		c.logger.DebugContext(ctx, "[iletimerkezi] "+msg, args...)
	}
}

type response struct {
	code    string
	message string
	raw     map[string]any
}

func (r *response) at(path ...string) any {
	var v any = r.raw
	for _, key := range path {
		m, ok := v.(map[string]any)
		if !ok {
			return nil
		}
		v = m[key]
	}

	return v
}

func (r *response) scalarAt(path ...string) string {
	s, _ := scalar(r.at(path...))

	return s
}

// post sends {"request": {"authentication": {...}, name: extra}} to path.
// İleti Merkezi takes the credentials in the body, not in a header.
func (c *Client) post(ctx context.Context, path, name string, extra any) (*response, error) {
	request := map[string]any{"authentication": map[string]string{"key": c.cfg.Key, "hash": c.cfg.Hash}}
	if name != "" {
		request[name] = extra
	}

	payload, err := json.Marshal(map[string]any{"request": request})
	if err != nil {
		return nil, fmt.Errorf("iletimerkezi: encoding request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+path, bytes.NewReader(payload))
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidConfig, err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	httpResp, err := c.http.Do(req)
	if err != nil {
		// The *url.Error repeats the URL; keep only the cause.
		var urlErr *url.Error
		if errors.As(err, &urlErr) {
			err = urlErr.Err
		}

		return nil, fmt.Errorf("iletimerkezi: request failed: %w", err)
	}
	defer httpResp.Body.Close()

	data, err := io.ReadAll(io.LimitReader(httpResp.Body, maxResponseBytes))
	if err != nil {
		return nil, fmt.Errorf("iletimerkezi: reading response: %w", err)
	}

	resp := &response{}
	_ = json.Unmarshal(data, &resp.raw)
	resp.code = resp.scalarAt("response", "status", "code")
	resp.message = resp.scalarAt("response", "status", "message")

	if resp.code == CodeOK {
		return resp, nil
	}

	code := resp.code
	if code == "" {
		code = CodeUnknown
		if httpResp.StatusCode < 200 || httpResp.StatusCode > 299 {
			code = strconv.Itoa(httpResp.StatusCode)
		}
	}

	return nil, &APIError{Code: code, Description: resp.message, HTTPStatus: httpResp.StatusCode}
}

func first(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}

	return ""
}

// scalar renders a JSON string or number as text.
func scalar(v any) (string, bool) {
	switch v := v.(type) {
	case string:
		return v, true
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64), true
	}

	return "", false
}

func amountOf(v any) (float64, bool) {
	switch v := v.(type) {
	case float64:
		return v, true
	case string:
		f, err := strconv.ParseFloat(strings.ReplaceAll(strings.TrimSpace(v), ",", "."), 64)

		return f, err == nil
	}

	return 0, false
}
