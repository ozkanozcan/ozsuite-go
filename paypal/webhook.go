package paypal

import (
	"bytes"
	"context"
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"hash/crc32"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
)

// The headers PayPal signs a webhook with.
const (
	AuthAlgoHeader         = "PAYPAL-AUTH-ALGO"
	CertURLHeader          = "PAYPAL-CERT-URL"
	TransmissionIDHeader   = "PAYPAL-TRANSMISSION-ID"
	TransmissionSigHeader  = "PAYPAL-TRANSMISSION-SIG"
	TransmissionTimeHeader = "PAYPAL-TRANSMISSION-TIME"
)

// CertHosts are the only hosts a webhook signing certificate may be downloaded from.
var CertHosts = []string{"api.paypal.com", "api-m.paypal.com", "api.sandbox.paypal.com", "api-m.sandbox.paypal.com"}

// WebhookEvent is an incoming webhook event, the counterpart of the PHP Events\WebhookEvent.
type WebhookEvent struct {
	ID           string
	EventType    string
	ResourceType string
	Summary      string
	CreateTime   string
	// Resource is the event's resource object ({} when it is missing).
	Resource Object
	// RawPayload is the whole decoded body.
	RawPayload Object
}

// WebhookEventFromObject builds an event from a decoded payload.
func WebhookEventFromObject(payload Object) WebhookEvent {
	text := func(key string) string {
		switch v := payload[key].(type) {
		case nil:
			return ""
		case string:
			return v
		default:
			raw, _ := json.Marshal(v)

			return string(raw)
		}
	}
	resource, ok := payload["resource"].(map[string]any)
	if !ok {
		resource = Object{}
	}
	if payload == nil {
		payload = Object{}
	}

	return WebhookEvent{
		ID: text("id"), EventType: text("event_type"), ResourceType: text("resource_type"),
		Summary: text("summary"), CreateTime: text("create_time"),
		Resource: resource, RawPayload: payload,
	}
}

// WebhookEventFromRawBody parses a request body. A body that is not a JSON object gives an empty event.
func WebhookEventFromRawBody(body []byte) WebhookEvent {
	var payload Object
	if err := json.Unmarshal(body, &payload); err != nil {
		payload = Object{}
	}

	return WebhookEventFromObject(payload)
}

// Is reports whether the event has the type, such as "PAYMENT.CAPTURE.COMPLETED".
func (e WebhookEvent) Is(eventType string) bool { return e.EventType == eventType }

// ResourceID returns resource.id, or "".
func (e WebhookEvent) ResourceID() string {
	id, _ := e.Resource["id"].(string)

	return id
}

// ResourceAs decodes the event's resource into dst, such as a *Capture.
func (e WebhookEvent) ResourceAs(dst any) error {
	raw, err := json.Marshal(e.Resource)
	if err != nil {
		return decodeErrorf("%v", err)
	}

	return decodeBody(raw, dst)
}

// WebhookHeaders are the signature headers of a webhook request.
type WebhookHeaders struct {
	AuthAlgo         string
	CertURL          string
	TransmissionID   string
	TransmissionSig  string
	TransmissionTime string
}

// WebhookHeadersFromHTTP reads the signature headers of a request.
func WebhookHeadersFromHTTP(h http.Header) WebhookHeaders {
	get := func(name string) string { return strings.TrimSpace(h.Get(name)) }

	return WebhookHeaders{
		AuthAlgo: get(AuthAlgoHeader), CertURL: get(CertURLHeader), TransmissionID: get(TransmissionIDHeader),
		TransmissionSig: get(TransmissionSigHeader), TransmissionTime: get(TransmissionTimeHeader),
	}
}

// IsComplete reports whether every header is present.
func (h WebhookHeaders) IsComplete() bool {
	return h.AuthAlgo != "" && h.CertURL != "" && h.TransmissionID != "" && h.TransmissionSig != "" && h.TransmissionTime != ""
}

// IsValidCertURL reports whether url is https on a PayPal host (CertHosts), the only place PayPal certificates come from.
func IsValidCertURL(raw string) bool {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Scheme != "https" || parsed.User != nil {
		return false
	}

	return slices.Contains(CertHosts, parsed.Hostname())
}

func isJSONObject(body []byte) bool {
	var obj map[string]json.RawMessage

	return json.Unmarshal(body, &obj) == nil && obj != nil
}

// VerifyWebhookSignature posts a prepared body to PayPal's verify-webhook-signature endpoint and returns the answer.
func (c *Client) VerifyWebhookSignature(ctx context.Context, body any) (Object, error) {
	return c.call(ctx, http.MethodPost, "v1/notifications/verify-webhook-signature", body)
}

// VerifyWebhook verifies a webhook through PayPal's API. rawBody must be the request body byte for byte:
// it is sent to PayPal unchanged, because re-encoding it breaks the signature. It returns false when
// PayPal says the signature is not valid, and an error wrapping ErrInvalidArgument for incomplete
// headers, an empty webhook id or a body that is not a JSON object.
func (c *Client) VerifyWebhook(ctx context.Context, headers WebhookHeaders, webhookID string, rawBody []byte) (bool, error) {
	if !headers.IsComplete() || webhookID == "" {
		return false, invalidf("Invalid headers or webhook id provided")
	}
	if !isJSONObject(rawBody) {
		return false, invalidf("Invalid webhook_event: expected the raw JSON request body")
	}
	fields, err := json.Marshal(Object{
		"auth_algo": headers.AuthAlgo, "cert_url": headers.CertURL, "transmission_id": headers.TransmissionID,
		"transmission_sig": headers.TransmissionSig, "transmission_time": headers.TransmissionTime, "webhook_id": webhookID,
	})
	if err != nil {
		return false, invalidf("%v", err)
	}
	// Splice the raw body in: json.Marshal of a decoded body could change key order and spacing.
	var body bytes.Buffer
	body.Write(fields[:len(fields)-1])
	body.WriteString(`,"webhook_event":`)
	body.Write(rawBody)
	body.WriteByte('}')

	req := newRequest(http.MethodPost, "v1/notifications/verify-webhook-signature")
	req.body, req.contentType = body.Bytes(), "application/json"
	var answer Object
	if err := c.do(ctx, req, &answer); err != nil {
		return false, err
	}

	return answer["verification_status"] == "SUCCESS", nil
}

// VerifyWebhookRequest is VerifyWebhook with the webhook id from the configuration (PAYPAL_WEBHOOK_ID).
func (c *Client) VerifyWebhookRequest(ctx context.Context, headers WebhookHeaders, rawBody []byte) (bool, error) {
	id := c.sh.config.WebhookID
	if id == "" {
		return false, configErrorf("No webhook id configured (PAYPAL_WEBHOOK_ID).")
	}

	return c.VerifyWebhook(ctx, headers, id, rawBody)
}

// VerifyWebhookLocally verifies a webhook without calling PayPal's verify endpoint: it downloads the
// signing certificate (only from https on a PayPal host, never following a redirect to another host),
// caches it, and checks the SHA256withRSA signature of "id|time|webhook_id|crc32(body)". It returns
// false for any failure. The certificate's trust comes from its PayPal URL, as in the PHP package.
func (c *Client) VerifyWebhookLocally(ctx context.Context, headers WebhookHeaders, webhookID string, rawBody []byte) bool {
	if !IsValidCertURL(headers.CertURL) {
		return false
	}
	pemData, ok := c.fetchCert(ctx, headers.CertURL)
	if !ok {
		return false
	}

	return VerifyWithCertificate(headers, webhookID, rawBody, []byte(pemData))
}

func (c *Client) fetchCert(ctx context.Context, certURL string) (string, bool) {
	c.sh.certMu.Lock()
	cached, ok := c.sh.certs[certURL]
	c.sh.certMu.Unlock()
	if ok {
		return cached, true
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet, certURL, nil)
	if err != nil {
		return "", false
	}
	httpReq.Header.Set("User-Agent", userAgent)
	resp, err := c.sh.doer.Do(httpReq)
	if err != nil {
		return "", false
	}
	defer resp.Body.Close()
	// A redirect must not lead off PayPal's hosts.
	if resp.Request != nil && resp.Request.URL != nil && !IsValidCertURL(resp.Request.URL.String()) {
		return "", false
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", false
	}
	text := string(raw)
	// Failures (and redirect bodies) are not cached, so the next request tries again.
	if resp.StatusCode != http.StatusOK || !strings.Contains(text, "-----BEGIN CERTIFICATE-----") {
		return "", false
	}
	c.sh.certMu.Lock()
	c.sh.certs[certURL] = text
	c.sh.certMu.Unlock()

	return text, true
}

// VerifyWithCertificate checks a webhook signature against a PEM certificate, with no network access.
// The signed message is "transmission_id|transmission_time|webhook_id|crc32(raw body)" (CRC32 as an
// unsigned decimal) and the algorithm must be SHA256withRSA.
func VerifyWithCertificate(headers WebhookHeaders, webhookID string, rawBody, certPEM []byte) bool {
	if headers.TransmissionID == "" || headers.TransmissionTime == "" || headers.TransmissionSig == "" {
		return false
	}
	algorithm := strings.ToUpper(headers.AuthAlgo)
	if algorithm == "" {
		algorithm = "SHA256WITHRSA"
	}
	if algorithm != "SHA256WITHRSA" {
		return false
	}
	signature, err := base64.StdEncoding.DecodeString(headers.TransmissionSig)
	if err != nil {
		return false
	}
	block, _ := pem.Decode(certPEM)
	if block == nil || block.Type != "CERTIFICATE" {
		return false
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return false
	}
	key, ok := cert.PublicKey.(*rsa.PublicKey)
	if !ok {
		return false
	}
	message := fmt.Sprintf("%s|%s|%s|%d", headers.TransmissionID, headers.TransmissionTime, webhookID, crc32.ChecksumIEEE(rawBody))
	digest := sha256.Sum256([]byte(message))

	return rsa.VerifyPKCS1v15(key, crypto.SHA256, digest[:], signature) == nil
}
