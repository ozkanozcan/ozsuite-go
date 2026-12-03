package paypal

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"strings"
)

// IPNStatus is PayPal's answer to an IPN verification.
type IPNStatus int

const (
	// IPNInvalid means PayPal did not send this message.
	IPNInvalid IPNStatus = iota
	// IPNVerified means PayPal sent this message.
	IPNVerified
)

// IsVerified reports whether the message is genuine.
func (s IPNStatus) IsVerified() bool { return s == IPNVerified }

// IPNField is one field of an IPN message.
type IPNField struct{ Key, Value string }

// ParseIPNMessage splits an IPN body into its fields, in order, decoding + and %XX. A malformed escape is kept as is.
func ParseIPNMessage(rawBody string) []IPNField {
	var fields []IPNField
	for _, pair := range strings.Split(rawBody, "&") {
		if pair == "" {
			continue
		}
		key, value, _ := strings.Cut(pair, "=")
		fields = append(fields, IPNField{decodeComponent(key), decodeComponent(value)})
	}

	return fields
}

func decodeComponent(text string) string {
	out := make([]byte, 0, len(text))
	for i := 0; i < len(text); i++ {
		switch ch := text[i]; {
		case ch == '+':
			out = append(out, ' ')
		case ch == '%' && i+2 < len(text) && isHex(text[i+1]) && isHex(text[i+2]):
			out = append(out, unhex(text[i+1])<<4|unhex(text[i+2]))
			i += 2
		default:
			out = append(out, ch)
		}
	}

	return string(out)
}

func isHex(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F'
}

func unhex(c byte) byte {
	switch {
	case c >= '0' && c <= '9':
		return c - '0'
	case c >= 'a' && c <= 'f':
		return c - 'a' + 10
	default:
		return c - 'A' + 10
	}
}

// VerifyIPN verifies a classic Instant Payment Notification: it posts the message back to PayPal, unchanged
// and prefixed with cmd=_notify-validate, and returns IPNVerified or IPNInvalid. rawBody must be the
// request body exactly as received.
func (c *Client) VerifyIPN(ctx context.Context, rawBody string) (IPNStatus, error) {
	return c.VerifyIPNAt(ctx, c.sh.config.Mode.IPNURL(), rawBody)
}

// VerifyIPNAt is VerifyIPN against another URL, for tests and proxies.
func (c *Client) VerifyIPNAt(ctx context.Context, ipnURL, rawBody string) (IPNStatus, error) {
	body := "cmd=_notify-validate"
	if rawBody != "" {
		body += "&" + rawBody
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, ipnURL, bytes.NewReader([]byte(body)))
	if err != nil {
		return IPNInvalid, invalidf("%v", err)
	}
	httpReq.Header.Set("User-Agent", "ozsuite-go-paypal-IPN-Verification")
	httpReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := c.sh.doer.Do(httpReq)
	if err != nil {
		return IPNInvalid, classify(err)
	}
	defer resp.Body.Close()
	answer, err := io.ReadAll(io.LimitReader(resp.Body, 1<<16))
	if err != nil {
		return IPNInvalid, classify(err)
	}
	if resp.StatusCode >= 400 {
		return IPNInvalid, newAPIError(resp.StatusCode, answer, "")
	}
	switch strings.TrimSpace(string(answer)) {
	case "VERIFIED":
		return IPNVerified, nil
	case "INVALID":
		return IPNInvalid, nil
	default:
		return IPNInvalid, decodeErrorf("Unexpected IPN answer: %s", strings.TrimSpace(string(answer)))
	}
}
