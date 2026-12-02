// Package mutlucell is a client for the Mutlucell XML SMS gateway.
//
// It sends single, 1:N and N:N messages, cancels scheduled packages, queries
// the credit, the originators and delivery reports, and manages the blacklist.
// It depends only on the standard library. Typical use:
//
//	client, err := mutlucell.New(mutlucell.Config{Username: "...", Password: "...", Originator: "MYBRAND"})
//	receipt, err := client.Send(ctx, mutlucell.Message{To: "0532 123 45 67", Text: "Merhaba"})
//
// Mutlucell refusals are returned as *APIError; local problems wrap exported
// sentinel errors. Both report Permanent() for retry decisions.
package mutlucell

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	// maxXMLBytes is the documented size limit of one XML request.
	maxXMLBytes      = 8 * 1024 * 1024
	maxResponseBytes = 8 * 1024 * 1024

	pathSend            = "/smsgw-ws/sndblkex"
	pathCancel          = "/smsgw-ws/cnclblkex"
	pathBalance         = "/smsgw-ws/gtcrdtex"
	pathOriginators     = "/smsgw-ws/gtorgex"
	pathReport          = "/smsgw-ws/gtblkrprtex"
	pathBlacklist       = "/smsgw-ws/gtblklst"
	pathBlacklistAdd    = "/smsgw-ws/addblklst"
	pathBlacklistDelete = "/smsgw-ws/dltblklst"
)

// Client talks to the Mutlucell XML gateway. It is safe for concurrent use.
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
	if cfg.Charset == "" {
		cfg.Charset = CharsetTurkish
	}
	cfg.Originator = strings.TrimSpace(cfg.Originator)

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

// SendReceipt is Mutlucell's answer to an accepted send request.
type SendReceipt struct {
	// ID is the package id, used to read the report or to cancel a scheduled send.
	ID string `json:"id"`
	// Credits is the credit spent, nil when Mutlucell did not report it.
	Credits *float64 `json:"credits,omitempty"`
	// Messages is how many mesaj entries (texts) were submitted.
	Messages int `json:"messages"`
	// Recipients is how many recipient numbers were submitted.
	Recipients int `json:"recipients"`
}

// Balance is the remaining credit of the account.
type Balance struct {
	// Credits is the remaining credit (kontor).
	Credits float64 `json:"credits"`
}

// DeliveryStatus is the delivery state of one number in a package report.
type DeliveryStatus struct {
	// Number is the number as Mutlucell reports it (905XXXXXXXXX).
	Number string `json:"number"`
	// Code is the numeric state, see DescribeStatus.
	Code int `json:"code"`
}

// Description is the documented English description of the state, empty when it is not documented.
func (s DeliveryStatus) Description() string {
	text, _ := DescribeStatus(s.Code)

	return text.EN
}

// DescriptionTR is Description in Turkish.
func (s DeliveryStatus) DescriptionTR() string {
	text, _ := DescribeStatus(s.Code)

	return text.TR
}

// IsDelivered reports state 3: the message reached the phone.
func (s DeliveryStatus) IsDelivered() bool { return s.Code == 3 }

// BlacklistResult is the result of a blacklist change.
type BlacklistResult struct {
	// Count is how many numbers were added or removed (duplicates count once).
	Count uint64 `json:"count"`
}

// Send sends msg to msg.To.
func (c *Client) Send(ctx context.Context, msg Message) (*SendReceipt, error) {
	if strings.TrimSpace(msg.To) == "" {
		return nil, ErrMissingRecipient
	}

	return c.SendMany(ctx, []string{msg.To}, msg)
}

// SendMany sends msg.Text to every number in one mesaj element (1:N). msg.To
// is ignored. One invalid number fails the whole call before Mutlucell is
// contacted; an empty list is ErrNothingToSend.
func (c *Client) SendMany(ctx context.Context, numbers []string, msg Message) (*SendReceipt, error) {
	if err := msg.Validate(); err != nil {
		return nil, err
	}
	phones, err := parseNumbers(numbers)
	if err != nil {
		return nil, err
	}
	if len(phones) == 0 {
		return nil, ErrNothingToSend
	}

	return c.submit(ctx, []node{mesaj(msg.Text, phones)}, 1, len(phones), msg.Options)
}

// SendBulk sends a different text to each recipient in one request (N:N): one
// mesaj element per entry. The options apply to the whole request.
func (c *Client) SendBulk(ctx context.Context, entries []Entry, opts Options) (*SendReceipt, error) {
	if len(entries) == 0 {
		return nil, ErrNothingToSend
	}
	if err := opts.validate(); err != nil {
		return nil, err
	}

	nodes := make([]node, len(entries))
	for i, e := range entries {
		if strings.TrimSpace(e.Text) == "" {
			return nil, ErrEmptyMessage
		}
		phone, err := ParsePhone(e.To)
		if err != nil {
			return nil, err
		}
		nodes[i] = mesaj(e.Text, []PhoneNumber{phone})
	}

	return c.submit(ctx, nodes, len(entries), len(entries), opts)
}

func (c *Client) submit(ctx context.Context, nodes []node, messages, recipients int, opts Options) (*SendReceipt, error) {
	originator, err := c.originator(opts)
	if err != nil {
		return nil, err
	}

	attrs := c.credentials()
	if originator != "" {
		attrs = append(attrs, attr{"org", originator})
	}

	charset := c.cfg.Charset
	if opts.Charset != "" {
		charset, _ = ParseCharset(string(opts.Charset))
	}
	if value := charset.attribute(); value != "" {
		attrs = append(attrs, attr{"charset", value})
	}
	if !opts.StartAt.IsZero() {
		attrs = append(attrs, attr{"tarih", formatDate(opts.StartAt)})
	}
	if !opts.StopAt.IsZero() {
		attrs = append(attrs, attr{"bitis", formatDate(opts.StopAt)})
	}

	appendLink := c.cfg.AppendUnsubscribeLink
	if opts.AppendUnsubscribeLink != nil {
		appendLink = *opts.AppendUnsubscribeLink
	}
	if appendLink {
		attrs = append(attrs, attr{"addLinkToEnd", "true"})
	}
	if code := strings.TrimSpace(first(opts.BrandCode, c.cfg.BrandCode)); code != "" {
		attrs = append(attrs, attr{"brandCode", code})
	}

	c.debug(ctx, "sending SMS", "originator", originator, "messages", messages, "recipients", recipients)

	body, err := document("smspack", attrs, nodes)
	if err != nil {
		return nil, err
	}
	if len(body) > maxXMLBytes {
		return nil, ErrPayloadTooLarge
	}

	answer, err := c.post(ctx, EndpointSend, pathSend, body)
	if err != nil {
		return nil, err
	}
	data, err := success(EndpointSend, answer)
	if err != nil {
		return nil, err
	}

	id, creditText, hasCredits := strings.Cut(data, "#")
	id = strings.TrimSpace(id)
	if id == "" || !isAlphanumeric(id) {
		return nil, unexpected(answer.body)
	}
	receipt := &SendReceipt{ID: id, Messages: messages, Recipients: recipients}
	if hasCredits {
		if credits, ok := parseNumber(creditText); ok {
			receipt.Credits = &credits
		}
	}

	return receipt, nil
}

// Cancel cancels a scheduled package by the ID of its SendReceipt and returns
// the refunded credit. A failed cancellation is an *APIError with code "27".
func (c *Client) Cancel(ctx context.Context, id string) (float64, error) {
	body, err := c.request("smsiptal", []attr{{"id", id}}, nil)
	if err != nil {
		return 0, err
	}
	answer, err := c.post(ctx, EndpointCancel, pathCancel, body)
	if err != nil {
		return 0, err
	}

	return numberAfterDollar(EndpointCancel, answer)
}

// Balance queries the remaining credit.
func (c *Client) Balance(ctx context.Context) (*Balance, error) {
	body, err := c.request("smskredi", nil, nil)
	if err != nil {
		return nil, err
	}
	answer, err := c.post(ctx, EndpointBalance, pathBalance, body)
	if err != nil {
		return nil, err
	}
	credits, err := numberAfterDollar(EndpointBalance, answer)
	if err != nil {
		return nil, err
	}

	return &Balance{Credits: credits}, nil
}

// Originators lists the originators (sender names) of the account.
func (c *Client) Originators(ctx context.Context) ([]string, error) {
	text, err := c.list(ctx, EndpointOriginators, pathOriginators, "smsorig", nil, nil)
	if err != nil {
		return nil, err
	}

	return strings.Fields(text), nil
}

// Report returns the delivery report of a package, one DeliveryStatus per
// number. Mutlucell asks to wait one minute after sending and to poll at most
// every 15 minutes, otherwise the account may be blocked.
func (c *Client) Report(ctx context.Context, id string) ([]DeliveryStatus, error) {
	text, err := c.list(ctx, EndpointReport, pathReport, "smsrapor", []attr{{"id", id}}, nil)
	if err != nil {
		return nil, err
	}

	var statuses []DeliveryStatus
	for _, line := range strings.Split(text, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		code, err := strconv.Atoi(fields[1])
		if err != nil || code < 0 || code > math.MaxUint16 {
			continue
		}
		statuses = append(statuses, DeliveryStatus{Number: fields[0], Code: code})
	}

	return statuses, nil
}

// Blacklist returns the blacklisted numbers (ten digits each).
func (c *Client) Blacklist(ctx context.Context) ([]string, error) {
	text, err := c.list(ctx, EndpointBlacklist, pathBlacklist, "blacklist", nil, nil)
	if err != nil {
		return nil, err
	}

	return strings.Fields(text), nil
}

// AddToBlacklist blocks SMS to these numbers.
func (c *Client) AddToBlacklist(ctx context.Context, numbers []string) (*BlacklistResult, error) {
	return c.changeBlacklist(ctx, EndpointBlacklistAdd, pathBlacklistAdd, "addblacklist", numbers)
}

// RemoveFromBlacklist allows SMS to these numbers again.
func (c *Client) RemoveFromBlacklist(ctx context.Context, numbers []string) (*BlacklistResult, error) {
	return c.changeBlacklist(ctx, EndpointBlacklistDelete, pathBlacklistDelete, "dltblacklist", numbers)
}

// ClearBlacklist empties the whole blacklist (isAll). The official example for
// this call is not well-formed XML, so the request follows its evident intent:
// <dltblacklist ...><isAll>true</isAll></dltblacklist>.
func (c *Client) ClearBlacklist(ctx context.Context) (*BlacklistResult, error) {
	body, err := c.request("dltblacklist", nil, []node{textNode("isAll", "true")})
	if err != nil {
		return nil, err
	}

	return c.blacklistResult(ctx, EndpointBlacklistDelete, pathBlacklistDelete, body)
}

func (c *Client) changeBlacklist(ctx context.Context, endpoint Endpoint, path, root string, numbers []string) (*BlacklistResult, error) {
	phones, err := parseNumbers(numbers)
	if err != nil {
		return nil, err
	}
	if len(phones) == 0 {
		return nil, ErrNothingToSend
	}
	body, err := c.request(root, nil, []node{textNode("nums", joinNumbers(phones))})
	if err != nil {
		return nil, err
	}

	return c.blacklistResult(ctx, endpoint, path, body)
}

func (c *Client) blacklistResult(ctx context.Context, endpoint Endpoint, path, body string) (*BlacklistResult, error) {
	answer, err := c.post(ctx, endpoint, path, body)
	if err != nil {
		return nil, err
	}
	data, err := success(endpoint, answer)
	if err != nil {
		return nil, err
	}
	count, perr := strconv.ParseUint(strings.TrimSpace(data), 10, 64)
	if perr != nil {
		return nil, unexpected(answer.body)
	}

	return &BlacklistResult{Count: count}, nil
}

// list runs a request whose success answer is plain text: a list, or a bare
// error code of one or two digits.
func (c *Client) list(ctx context.Context, endpoint Endpoint, path, root string, attrs []attr, children []node) (string, error) {
	body, err := c.request(root, attrs, children)
	if err != nil {
		return "", err
	}
	answer, err := c.post(ctx, endpoint, path, body)
	if err != nil {
		return "", err
	}
	text := strings.TrimSpace(answer.body)
	if !answer.ok() || (text != "" && len(text) <= 2 && isDigits(text)) {
		return "", apiError(endpoint, answer)
	}

	return text, nil
}

// credentials are the ka and pwd attributes every request starts with.
func (c *Client) credentials() []attr {
	return []attr{{"ka", c.cfg.Username}, {"pwd", c.cfg.Password}}
}

// request renders a non-send request: credentials plus the given attributes and children.
func (c *Client) request(root string, attrs []attr, children []node) (string, error) {
	return document(root, append(c.credentials(), attrs...), children)
}

func (c *Client) originator(opts Options) (string, error) {
	return checkOriginator(first(opts.Originator, c.cfg.Originator))
}

func (c *Client) debug(ctx context.Context, msg string, args ...any) {
	if c.logger != nil {
		c.logger.DebugContext(ctx, "[mutlucell] "+msg, args...)
	}
}

type answer struct {
	status int
	body   string
}

func (a answer) ok() bool { return a.status >= 200 && a.status < 300 }

func (c *Client) post(ctx context.Context, endpoint Endpoint, path, body string) (answer, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+path, bytes.NewReader([]byte(body)))
	if err != nil {
		return answer{}, fmt.Errorf("%w: %w", ErrInvalidConfig, err)
	}
	req.Header.Set("Content-Type", "text/xml; charset=UTF-8")

	resp, err := c.http.Do(req)
	if err != nil {
		// The *url.Error repeats the URL; keep only the cause.
		var urlErr *url.Error
		if errors.As(err, &urlErr) {
			err = urlErr.Err
		}

		return answer{}, fmt.Errorf("mutlucell: %s request failed: %w", endpoint, err)
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return answer{}, fmt.Errorf("mutlucell: reading response: %w", err)
	}

	return answer{status: resp.StatusCode, body: string(data)}, nil
}

func mesaj(text string, numbers []PhoneNumber) node {
	return groupNode("mesaj", textNode("metin", text), textNode("nums", joinNumbers(numbers)))
}

func joinNumbers(numbers []PhoneNumber) string {
	parts := make([]string, len(numbers))
	for i, n := range numbers {
		parts[i] = n.International()
	}

	return strings.Join(parts, ",")
}

func parseNumbers(numbers []string) ([]PhoneNumber, error) {
	phones := make([]PhoneNumber, len(numbers))
	for i, n := range numbers {
		phone, err := ParsePhone(n)
		if err != nil {
			return nil, err
		}
		phones[i] = phone
	}

	return phones, nil
}

// apiError is the error for an answer that is not a success: the body when it
// is a bare code of up to three digits, else http_<status>.
func apiError(endpoint Endpoint, a answer) error {
	code := fmt.Sprintf("http_%d", a.status)
	if body := strings.TrimSpace(a.body); body != "" && len(body) <= 3 && isDigits(body) {
		code = body
	}

	return &APIError{Endpoint: endpoint, Code: code, HTTPStatus: a.status}
}

// success returns the text after the $ of a success answer, or the error the answer is.
func success(endpoint Endpoint, a answer) (string, error) {
	data, ok := strings.CutPrefix(strings.TrimSpace(a.body), "$")
	if !ok {
		return "", apiError(endpoint, a)
	}

	return data, nil
}

func numberAfterDollar(endpoint Endpoint, a answer) (float64, error) {
	data, err := success(endpoint, a)
	if err != nil {
		return 0, err
	}
	number, ok := parseNumber(data)
	if !ok {
		return 0, unexpected(a.body)
	}

	return number, nil
}

func unexpected(body string) error {
	body = strings.TrimSpace(body)
	if r := []rune(body); len(r) > 64 {
		body = string(r[:64])
	}

	return fmt.Errorf("%w: [%s]", ErrUnexpectedResponse, body)
}

// parseNumber reads a decimal number, accepting a comma as the decimal separator.
func parseNumber(text string) (float64, bool) {
	f, err := strconv.ParseFloat(strings.ReplaceAll(strings.TrimSpace(text), ",", "."), 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
		return 0, false
	}

	return f, true
}

func isDigits(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}

	return s != ""
}

func isAlphanumeric(s string) bool {
	for _, r := range s {
		if !(r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z') {
			return false
		}
	}

	return s != ""
}

func first(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}

	return ""
}
