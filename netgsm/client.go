// Package netgsm is a client for the NetGSM SMS REST v2 API.
//
// It sends single, 1:N and N:N messages, OTP messages, cancels scheduled jobs
// and queries the balance. It depends only on the standard library. Typical use:
//
//	client, err := netgsm.New(netgsm.Config{Usercode: "...", Password: "...", Header: "MYBRAND"})
//	receipt, err := client.Send(ctx, netgsm.Message{To: "0532 123 45 67", Text: "Merhaba"})
//
// NetGSM refusals are returned as *APIError; local problems wrap exported
// sentinel errors. Both report Permanent() for retry decisions.
package netgsm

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

// Client talks to the NetGSM REST v2 API. It is safe for concurrent use.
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

// WithLogger makes the client log one debug line per send. Message texts and
// the password are never logged.
func WithLogger(l *slog.Logger) Option {
	return func(client *Client) { client.logger = l }
}

// New builds a client. A bad config or option returns an error wrapping ErrInvalidConfig.
func New(cfg Config, opts ...Option) (*Client, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	if cfg.Encoding == "" {
		cfg.Encoding = EncodingTurkish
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

// SendReceipt is NetGSM's answer to an accepted send request.
type SendReceipt struct {
	// Code is "00", or "01"/"02" when NetGSM corrected a date.
	Code string `json:"code"`
	// Description is NetGSM's description, possibly empty.
	Description string `json:"description,omitempty"`
	// JobID identifies the job, for cancelling a scheduled send or querying reports.
	JobID string `json:"job_id,omitempty"`
	// Messages is how many messages were submitted.
	Messages int `json:"messages"`
}

// Send sends msg to msg.To.
func (c *Client) Send(ctx context.Context, msg Message) (*SendReceipt, error) {
	if strings.TrimSpace(msg.To) == "" {
		return nil, ErrMissingRecipient
	}

	return c.SendMany(ctx, []string{msg.To}, msg)
}

// SendMany sends msg.Text to every number in one request (1:N). msg.To is
// ignored. One invalid number fails the whole call before NetGSM is contacted.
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

// SendBulk sends a different text to each recipient in one request (N:N).
// The options apply to the whole request.
func (c *Client) SendBulk(ctx context.Context, entries []Entry, opts Options) (*SendReceipt, error) {
	if len(entries) == 0 {
		return nil, ErrNothingToSend
	}
	if err := opts.validate(); err != nil {
		return nil, err
	}

	messages := make([]map[string]string, len(entries))
	for i, e := range entries {
		if err := (Message{Text: e.Text}).Validate(); err != nil {
			return nil, err
		}
		number, err := NormalizePhone(e.To)
		if err != nil {
			return nil, err
		}
		messages[i] = map[string]string{"msg": e.Text, "no": number}
	}

	header, err := c.header(opts)
	if err != nil {
		return nil, err
	}

	body := map[string]any{"msgheader": header, "messages": messages}

	encoding := c.cfg.Encoding
	if opts.Encoding != "" {
		encoding, _ = ParseEncoding(string(opts.Encoding))
	}
	if encoding == EncodingTurkish {
		body["encoding"] = "TR"
	}
	if filter := first(opts.IYSFilter, c.cfg.IYSFilter); filter != "" {
		body["iysfilter"] = filter
	}
	if c.cfg.PartnerCode != "" {
		body["partnercode"] = c.cfg.PartnerCode
	}
	c.addAppName(body)
	if !opts.StartAt.IsZero() {
		body["startdate"] = formatDate(opts.StartAt)
	}
	if !opts.StopAt.IsZero() {
		body["stopdate"] = formatDate(opts.StopAt)
	}

	c.debug(ctx, "sending SMS", "header", header, "messages", len(entries))

	resp, err := c.post(ctx, EndpointSend, "/sms/rest/v2/send", body)
	if err != nil {
		return nil, err
	}

	return &SendReceipt{Code: resp.code, Description: resp.description, JobID: resp.jobID, Messages: len(entries)}, nil
}

// SendOTP sends a one-time-password SMS through /sms/rest/v2/otp. The OTP
// endpoint takes one number and text and ignores encoding, schedule and IYS
// options; only opts.Header is used.
func (c *Client) SendOTP(ctx context.Context, to, text string, opts Options) (*SendReceipt, error) {
	if err := (Message{Text: text}).Validate(); err != nil {
		return nil, err
	}
	number, err := NormalizePhone(to)
	if err != nil {
		return nil, err
	}
	header, err := c.header(opts)
	if err != nil {
		return nil, err
	}

	body := map[string]any{"msgheader": header, "msg": text, "no": number}
	c.addAppName(body)

	c.debug(ctx, "sending OTP SMS", "header", header)

	resp, err := c.post(ctx, EndpointOTP, "/sms/rest/v2/otp", body)
	if err != nil {
		return nil, err
	}

	return &SendReceipt{Code: resp.code, Description: resp.description, JobID: resp.jobID, Messages: 1}, nil
}

// Cancel cancels a scheduled send by its job id. An unknown id is an *APIError with code "60".
func (c *Client) Cancel(ctx context.Context, jobID string) error {
	body := map[string]any{"jobid": jobID}
	c.addAppName(body)

	_, err := c.post(ctx, EndpointCancel, "/sms/rest/v2/cancel", body)

	return err
}

// BalanceEntry is one entry of a balance answer.
type BalanceEntry struct {
	// Name is the package or credit name, when NetGSM sends one.
	Name string `json:"name,omitempty"`
	// Amount is the amount.
	Amount float64 `json:"amount"`
}

// Balance is NetGSM's answer to a balance query.
type Balance struct {
	// Entries are the parsed entries.
	Entries []BalanceEntry `json:"entries"`
	// Raw is the full response, in case its shape differs from what is parsed.
	Raw json.RawMessage `json:"raw"`
}

// Total is the sum of all entries.
func (b Balance) Total() float64 {
	var total float64
	for _, e := range b.Entries {
		total += e.Amount
	}

	return total
}

// Balance queries the credit balance (stip 2). NetGSM's public material does
// not fully specify the response, so Balance.Raw keeps the whole answer.
func (c *Client) Balance(ctx context.Context) (*Balance, error) { return c.queryBalance(ctx, 2) }

// Packages queries package and campaign balances (stip 1).
func (c *Client) Packages(ctx context.Context) (*Balance, error) { return c.queryBalance(ctx, 1) }

func (c *Client) queryBalance(ctx context.Context, stip int) (*Balance, error) {
	body := map[string]any{"usercode": c.cfg.Usercode, "password": c.cfg.Password, "stip": stip}

	resp, err := c.post(ctx, EndpointBalance, "/balance", body)
	if err != nil {
		return nil, err
	}

	return &Balance{Entries: parseBalance(resp.raw["balance"]), Raw: resp.rawBody}, nil
}

func (c *Client) header(opts Options) (string, error) {
	header := strings.TrimSpace(first(opts.Header, c.cfg.Header))
	if header == "" {
		return "", ErrMissingHeader
	}

	return header, nil
}

func (c *Client) addAppName(body map[string]any) {
	if c.cfg.AppName != "" {
		body["appname"] = c.cfg.AppName
	}
}

func (c *Client) debug(ctx context.Context, msg string, args ...any) {
	if c.logger != nil {
		c.logger.DebugContext(ctx, "[netgsm] "+msg, args...)
	}
}

type response struct {
	code        string
	description string
	jobID       string
	raw         map[string]any
	rawBody     json.RawMessage
}

func (c *Client) post(ctx context.Context, endpoint Endpoint, path string, body any) (*response, error) {
	payload, err := json.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("netgsm: encoding request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+path, bytes.NewReader(payload))
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidConfig, err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	// The balance endpoint takes the credentials in its body; every other endpoint uses Basic auth.
	if endpoint != EndpointBalance {
		req.SetBasicAuth(c.cfg.Usercode, c.cfg.Password)
	}

	httpResp, err := c.http.Do(req)
	if err != nil {
		// The *url.Error repeats the URL; keep only the cause.
		var urlErr *url.Error
		if errors.As(err, &urlErr) {
			err = urlErr.Err
		}

		return nil, fmt.Errorf("netgsm: request failed: %w", err)
	}
	defer httpResp.Body.Close()

	data, err := io.ReadAll(io.LimitReader(httpResp.Body, maxResponseBytes))
	if err != nil {
		return nil, fmt.Errorf("netgsm: reading response: %w", err)
	}

	resp := &response{rawBody: json.RawMessage("null")}
	if json.Unmarshal(data, &resp.raw) == nil && len(data) > 0 {
		resp.rawBody = json.RawMessage(data)
	}
	code, hasCode := scalar(resp.raw["code"])
	resp.code = code
	resp.description, _ = resp.raw["description"].(string)
	resp.jobID, _ = scalar(firstValue(resp.raw, "jobid", "jobId"))

	success := httpResp.StatusCode >= 200 && httpResp.StatusCode < 300
	var accepted bool
	switch endpoint {
	case EndpointSend:
		accepted = code == CodeOK || code == CodeStartDateCorrected || code == CodeStopDateCorrected
	case EndpointBalance:
		accepted = (hasCode && code == CodeOK) || (!hasCode && success)
	default:
		accepted = code == CodeOK
	}

	if accepted {
		if !hasCode {
			resp.code = CodeOK
		}

		return resp, nil
	}

	if !hasCode {
		resp.code = CodeUndefined
	}

	return nil, &APIError{Endpoint: endpoint, Code: resp.code, Description: resp.description, HTTPStatus: httpResp.StatusCode}
}

func first(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}

	return ""
}

func firstValue(m map[string]any, keys ...string) any {
	for _, k := range keys {
		if v, ok := m[k]; ok {
			return v
		}
	}

	return nil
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

func parseBalance(v any) []BalanceEntry {
	switch v := v.(type) {
	case []any:
		var entries []BalanceEntry
		for _, item := range v {
			m, ok := item.(map[string]any)
			if !ok {
				continue
			}
			amount, ok := amountOf(m["amount"])
			if !ok {
				continue
			}
			name, _ := m["balance_name"].(string)
			entries = append(entries, BalanceEntry{Name: name, Amount: amount})
		}

		return entries
	case nil:
		return nil
	default:
		if amount, ok := amountOf(v); ok {
			return []BalanceEntry{{Amount: amount}}
		}
	}

	return nil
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
