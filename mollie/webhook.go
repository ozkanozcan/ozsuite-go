package mollie

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
)

// SignatureHeader carries the signature(s) of a next-gen webhook.
const SignatureHeader = "X-Mollie-Signature"

// EventTypes lists every event type Mollie documents, as subscribed to with eventTypes
// (WebhookEventType::getAll in the PHP SDK). https://docs.mollie.com/reference/webhooks-new
var EventTypes = []string{
	"*",
	"balance-transaction.created",
	"business-account-transfer.blocked", "business-account-transfer.failed", "business-account-transfer.initiated",
	"business-account-transfer.pending-review", "business-account-transfer.processed",
	"business-account-transfer.requested", "business-account-transfer.returned",
	"capture.failed", "capture.succeeded",
	"chargeback.received", "chargeback.reversed",
	"connect-balance-transfer.failed", "connect-balance-transfer.succeeded",
	"dispute.created", "dispute.resolved", "dispute.updated",
	"file.accepted", "file.failed", "file.rejected",
	"payment.authorized", "payment.canceled", "payment.expired", "payment.failed", "payment.paid", "payment.pending",
	"payment-link.paid",
	"payout.canceled", "payout.completed", "payout.failed", "payout.initiated", "payout.processing-at-bank",
	"profile.blocked", "profile.created", "profile.deleted", "profile.verified",
	"refund.canceled", "refund.failed", "refund.pending", "refund.processing", "refund.queued", "refund.refunded",
	"sales-invoice.canceled", "sales-invoice.created", "sales-invoice.issued", "sales-invoice.paid",
	"unmatched-credit-transfer.expired", "unmatched-credit-transfer.matched",
	"unmatched-credit-transfer.received", "unmatched-credit-transfer.returned",
}

// IsEventType reports whether a name is one of EventTypes.
func IsEventType(name string) bool {
	for _, t := range EventTypes {
		if t == name {
			return true
		}
	}

	return false
}

// SignatureValidator validates X-Mollie-Signature against one or more signing secrets
// (Mollie\Api\Webhooks\SignatureValidator): HMAC-SHA256 of the raw body in the form sha256=<hex>. A
// request is valid when any signature in the header matches any secret, which covers a rotation.
// Comparison is constant time.
type SignatureValidator struct{ secrets []string }

// NewSignatureValidator returns a validator for these secrets; empty secrets are dropped.
func NewSignatureValidator(secrets ...string) *SignatureValidator {
	v := &SignatureValidator{}
	for _, s := range secrets {
		if s = strings.TrimSpace(s); s != "" {
			v.secrets = append(v.secrets, s)
		}
	}

	return v
}

// ParseSecrets splits a comma separated list, the format of MOLLIE_WEBHOOK_SIGNING_SECRETS.
func ParseSecrets(list string) []string {
	var out []string
	for _, s := range strings.Split(list, ",") {
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, s)
		}
	}

	return out
}

// HasSecrets reports whether any secret is configured.
func (v *SignatureValidator) HasSecrets() bool { return v != nil && len(v.secrets) > 0 }

// String hides the secrets.
func (v *SignatureValidator) String() string {
	return fmt.Sprintf("SignatureValidator{secrets: %d}", len(v.secrets))
}

// Sign returns the X-Mollie-Signature value for a body, as Mollie would send it (useful in tests).
func Sign(body []byte, secret string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)

	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

// Validate checks the raw body against the header value, which may hold several signatures
// separated by commas. It returns an error wrapping ErrInvalidSignature when no secret is configured,
// the header is missing or malformed, or no signature matches.
func (v *SignatureValidator) Validate(body []byte, header string) error {
	if !v.HasSecrets() {
		return fmt.Errorf("%w: no signing secrets are set", ErrInvalidSignature)
	}
	wellFormed, present := false, false
	for _, part := range strings.Split(header, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		present = true
		digest, ok := strings.CutPrefix(part, "sha256=")
		if !ok {
			continue
		}
		want, err := hex.DecodeString(digest)
		if err != nil || len(want) != sha256.Size {
			continue
		}
		wellFormed = true
		for _, secret := range v.secrets {
			mac := hmac.New(sha256.New, []byte(secret))
			mac.Write(body)
			if hmac.Equal(mac.Sum(nil), want) {
				return nil
			}
		}
	}
	switch {
	case !present:
		return fmt.Errorf("%w: the signature header is missing", ErrInvalidSignature)
	case !wellFormed:
		return fmt.Errorf("%w: the signature is not in the sha256=<hex> format", ErrInvalidSignature)
	}

	return fmt.Errorf("%w: the signature does not match", ErrInvalidSignature)
}

// Event is a next-gen webhook event (Mollie\Api\Webhooks\Events\BaseEvent). With a full payload the
// Embedded map holds a snapshot of the changed object (read it with Entity); with a simple payload
// only EntityID is set, so fetch the object.
type Event struct {
	Resource  string                     `json:"resource"`
	ID        string                     `json:"id"`
	Type      string                     `json:"type"`
	EntityID  string                     `json:"entityId"`
	CreatedAt string                     `json:"createdAt"`
	Embedded  map[string]json.RawMessage `json:"_embedded"`
	Links     map[string]*Link           `json:"_links"`
	// Raw is the complete payload.
	Raw json.RawMessage `json:"-"`
}

// ParseEvent reads a JSON payload.
func ParseEvent(body []byte) (Event, error) {
	var e Event
	if err := json.Unmarshal(body, &e); err != nil {
		return Event{}, fmt.Errorf("%w: webhook event: %v", ErrDecode, err)
	}
	e.Raw = append(json.RawMessage(nil), body...)

	return e, nil
}

// Is reports whether the event has this type, such as "payment.paid".
func (e Event) Is(eventType string) bool { return e.Type == eventType }

// Category is the part of the type before the dot: payment, refund, payment-link ...
func (e Event) Category() string {
	c, _, _ := strings.Cut(e.Type, ".")

	return c
}

// HasEntity reports whether the payload carries a snapshot.
func (e Event) HasEntity() bool { return len(e.Embedded["entity"]) > 0 }

// Entity decodes the snapshot into dst, such as *Payment.
func (e Event) Entity(dst any) error {
	raw := e.Embedded["entity"]
	if len(raw) == 0 {
		return fmt.Errorf("%w: the webhook payload has no embedded entity", ErrDecode)
	}

	return decode(raw, dst)
}

// ParseLegacyWebhook reads the id of a legacy webhook: Mollie posts id=tr_... as a form body, or a JSON
// object with an id. Legacy webhooks are unsigned, so fetch the object by id instead of trusting the
// request (Client.PaymentFromWebhook).
func ParseLegacyWebhook(body []byte) (string, error) {
	var obj struct {
		ID string `json:"id"`
	}
	if json.Unmarshal(body, &obj) == nil && obj.ID != "" {
		return obj.ID, nil
	}
	if values, err := url.ParseQuery(string(body)); err == nil && values.Get("id") != "" {
		return values.Get("id"), nil
	}

	return "", invalidf("the webhook body has no id")
}

// PaymentFromWebhook handles a legacy payment webhook: it reads the id from the body and fetches the
// payment from Mollie, so nothing in the request is trusted but the id.
func (c *Client) PaymentFromWebhook(ctx context.Context, body []byte) (*Payment, error) {
	id, err := ParseLegacyWebhook(body)
	if err != nil {
		return nil, err
	}

	return c.GetPayment(ctx, id)
}

// DefaultMaxWebhookBody is the largest webhook body the handler reads (1 MiB).
const DefaultMaxWebhookBody = 1 << 20

// WebhookHandler is an http.Handler for Mollie's signed webhook calls: it validates the signature and
// calls Handle with the Event. It answers:
//
//	405 for anything but POST (with an Allow header)
//	413 for a body over MaxBodyBytes
//	500 when no signing secret is configured, or Handle returned an error (Mollie then retries, so make
//	    Handle idempotent with Event.ID)
//	401 for a missing or invalid signature
//	400 for a body that is not a JSON object
//	200 with [] otherwise
//
// Mount it outside any CSRF protection: Mollie sends no CSRF token.
type WebhookHandler struct {
	// Validator checks the signature.
	Validator *SignatureValidator
	// Handle receives every verified event.
	Handle func(ctx context.Context, event Event) error
	// MaxBodyBytes caps the body (default DefaultMaxWebhookBody).
	MaxBodyBytes int64
	// Logger receives failures (default slog.Default).
	Logger *slog.Logger
}

func (h *WebhookHandler) logger() *slog.Logger {
	if h.Logger != nil {
		return h.Logger
	}

	return slog.Default()
}

// ServeHTTP implements http.Handler.
func (h *WebhookHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	event, status := h.Verify(r)
	if status != http.StatusOK {
		if status == http.StatusMethodNotAllowed {
			w.Header().Set("Allow", http.MethodPost)
		}
		http.Error(w, http.StatusText(status), status)

		return
	}
	if h.Handle != nil {
		if err := h.Handle(r.Context(), event); err != nil {
			h.logger().Error("[Mollie] webhook handler failed", "id", event.ID, "type", event.Type, "error", err)
			http.Error(w, "webhook handler failed", http.StatusInternalServerError)

			return
		}
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = io.WriteString(w, "[]")
}

// Verify checks a webhook request and returns the event with 200, or an empty event and the status to
// answer with. Use it to verify inside your own handler.
func (h *WebhookHandler) Verify(r *http.Request) (Event, int) {
	if r.Method != http.MethodPost {
		return Event{}, http.StatusMethodNotAllowed
	}
	limit := h.MaxBodyBytes
	if limit <= 0 {
		limit = DefaultMaxWebhookBody
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, limit+1))
	if err != nil {
		return Event{}, http.StatusBadRequest
	}
	if int64(len(body)) > limit {
		return Event{}, http.StatusRequestEntityTooLarge
	}
	if !h.Validator.HasSecrets() {
		h.logger().Error("[Mollie] No signing secrets for Mollie webhooks are set; refusing webhooks")

		return Event{}, http.StatusInternalServerError
	}
	if err := h.Validator.Validate(body, strings.Join(r.Header.Values(SignatureHeader), ",")); err != nil {
		if errors.Is(err, ErrInvalidSignature) {
			h.logger().Warn("[Mollie] rejected a webhook", "reason", err.Error())
		}

		return Event{}, http.StatusUnauthorized
	}
	event, err := ParseEvent(body)
	if err != nil {
		return Event{}, http.StatusBadRequest
	}

	return event, http.StatusOK
}
