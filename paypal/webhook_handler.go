package paypal

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
)

// DefaultMaxWebhookBody is the largest webhook body the handler reads (1 MiB).
const DefaultMaxWebhookBody = 1 << 20

// WebhookHandler is an http.Handler for PayPal's webhook calls: it verifies the signature and calls
// Handle with the event. It answers:
//
//	405 for anything but POST (with an Allow header)
//	413 for a body over MaxBodyBytes
//	500 when no webhook id is configured, the verification call failed, or Handle returned an error
//	    (PayPal then redelivers the event, so make Handle idempotent)
//	400 for a body that is not a JSON object, or missing signature headers
//	401 when the signature is rejected
//	200 otherwise
//
// Mount it on a route outside any CSRF protection: PayPal sends no CSRF token.
type WebhookHandler struct {
	// Client verifies signatures (through PayPal's API, or locally when Local is true).
	Client *Client
	// WebhookID is the id of the webhook; empty falls back to the client's configured WebhookID.
	WebhookID string
	// Local verifies with the signing certificate instead of PayPal's API.
	Local bool
	// MaxBodyBytes caps the body (default DefaultMaxWebhookBody).
	MaxBodyBytes int64
	// Handle receives every verified event.
	Handle func(ctx context.Context, event WebhookEvent) error
	// Logger receives verification and handler failures (default: slog.Default).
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
			h.logger().Error("[PayPal] webhook handler failed", "id", event.ID, "event_type", event.EventType, "error", err)
			http.Error(w, "webhook handler failed", http.StatusInternalServerError)

			return
		}
	}
	w.WriteHeader(http.StatusOK)
}

// Verify checks a webhook request and returns the event with 200, or an empty event and the status to answer with.
// Use it to verify inside your own handler.
func (h *WebhookHandler) Verify(r *http.Request) (WebhookEvent, int) {
	if r.Method != http.MethodPost {
		return WebhookEvent{}, http.StatusMethodNotAllowed
	}
	limit := h.MaxBodyBytes
	if limit <= 0 {
		limit = DefaultMaxWebhookBody
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, limit+1))
	if err != nil {
		return WebhookEvent{}, http.StatusBadRequest
	}
	if int64(len(body)) > limit {
		return WebhookEvent{}, http.StatusRequestEntityTooLarge
	}
	webhookID := h.WebhookID
	if webhookID == "" && h.Client != nil {
		webhookID = h.Client.sh.config.WebhookID
	}
	if webhookID == "" || h.Client == nil {
		h.logger().Error("[PayPal] PAYPAL_WEBHOOK_ID is not configured; refusing webhooks")

		return WebhookEvent{}, http.StatusInternalServerError
	}
	if !isJSONObject(body) {
		return WebhookEvent{}, http.StatusBadRequest
	}
	headers := WebhookHeadersFromHTTP(r.Header)
	if headers.TransmissionID == "" || headers.TransmissionSig == "" || headers.TransmissionTime == "" || headers.CertURL == "" {
		return WebhookEvent{}, http.StatusBadRequest
	}

	var verified bool
	if h.Local {
		verified = h.Client.VerifyWebhookLocally(r.Context(), headers, webhookID, body)
	} else {
		verified, err = h.Client.VerifyWebhook(r.Context(), headers, webhookID, body)
		if err != nil {
			if errors.Is(err, ErrInvalidArgument) {
				return WebhookEvent{}, http.StatusBadRequest
			}
			h.logger().Error("[PayPal] webhook verification failed", "error", err)

			return WebhookEvent{}, http.StatusInternalServerError
		}
	}
	if !verified {
		return WebhookEvent{}, http.StatusUnauthorized
	}

	return WebhookEventFromRawBody(body), http.StatusOK
}
