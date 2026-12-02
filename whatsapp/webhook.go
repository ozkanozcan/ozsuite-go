package whatsapp

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Webhook errors, raised while verifying or reading a notification from Meta.
// Test for them with errors.Is. They are permanent: delivering the same
// request again cannot succeed.
const (
	// ErrMissingVerifyToken means the configured verify token is empty
	// (WHATSAPP_VERIFY_TOKEN). The handshake is refused rather than accepted.
	ErrMissingVerifyToken sentinel = "whatsapp: webhook verify token is not configured"
	// ErrInvalidVerifyToken means hub.verify_token does not match the configured token.
	ErrInvalidVerifyToken sentinel = "whatsapp: webhook verify token does not match"
	// ErrInvalidVerifyRequest means the handshake query is not a subscribe
	// request with a challenge.
	ErrInvalidVerifyRequest sentinel = "whatsapp: invalid webhook verification request"
	// ErrMissingAppSecret means the configured app secret is empty
	// (WHATSAPP_APP_SECRET). Signatures cannot be verified, so requests are refused.
	ErrMissingAppSecret sentinel = "whatsapp: webhook app secret is not configured"
	// ErrInvalidSignature means the X-Hub-Signature-256 header is missing,
	// malformed or does not match the body.
	ErrInvalidSignature sentinel = "whatsapp: invalid webhook signature"
	// ErrInvalidWebhook means the notification body is not valid JSON of the
	// Cloud API notification shape.
	ErrInvalidWebhook sentinel = "whatsapp: invalid webhook payload"
	// ErrMissingMessageID means MarkAsRead was called without a message id.
	ErrMissingMessageID sentinel = "whatsapp: a message id is required"
)

// SignatureHeader is the request header that carries Meta's HMAC of the body.
const SignatureHeader = "X-Hub-Signature-256"

// DefaultMaxWebhookBytes is the largest notification body the handler reads
// unless WithMaxBodyBytes says otherwise.
const DefaultMaxWebhookBytes int64 = 4 << 20

// Delivery states of an outbound message, the Status field of a StatusUpdate.
const (
	// StatusSent means the message left WhatsApp's servers.
	StatusSent = "sent"
	// StatusDelivered means the message reached the recipient's device.
	StatusDelivered = "delivered"
	// StatusRead means the recipient read the message.
	StatusRead = "read"
	// StatusFailed means the message could not be delivered; see StatusUpdate.Err.
	StatusFailed = "failed"
)

// VerifyChallenge answers Meta's webhook verification handshake. query is the
// query string of the GET request (hub.mode, hub.verify_token, hub.challenge).
// It returns the challenge to write back with status 200. The token is
// compared in constant time, and an empty verifyToken always refuses with
// ErrMissingVerifyToken.
func VerifyChallenge(query url.Values, verifyToken string) (string, error) {
	if verifyToken == "" {
		return "", ErrMissingVerifyToken
	}
	if query.Get("hub.mode") != "subscribe" {
		return "", fmt.Errorf("%w: hub.mode must be subscribe", ErrInvalidVerifyRequest)
	}
	if !secureEqual(query.Get("hub.verify_token"), verifyToken) {
		return "", ErrInvalidVerifyToken
	}
	challenge := query.Get("hub.challenge")
	if challenge == "" {
		return "", fmt.Errorf("%w: hub.challenge is missing", ErrInvalidVerifyRequest)
	}

	return challenge, nil
}

// VerifySignature checks the X-Hub-Signature-256 header ("sha256=<hex>")
// against an HMAC-SHA256 of body keyed with appSecret. body must be the raw
// request bytes exactly as received, before any decoding. It returns
// ErrMissingAppSecret for an empty secret and ErrInvalidSignature (wrapped)
// for a missing, malformed or wrong signature.
func VerifySignature(body []byte, header, appSecret string) error {
	if appSecret == "" {
		return ErrMissingAppSecret
	}
	header = strings.TrimSpace(header)
	if header == "" {
		return fmt.Errorf("%w: %s header is missing", ErrInvalidSignature, SignatureHeader)
	}
	digest, ok := strings.CutPrefix(header, "sha256=")
	if !ok {
		return fmt.Errorf("%w: header must start with sha256=", ErrInvalidSignature)
	}
	got, err := hex.DecodeString(digest)
	if err != nil {
		return fmt.Errorf("%w: header is not hexadecimal", ErrInvalidSignature)
	}

	mac := hmac.New(sha256.New, []byte(appSecret))
	mac.Write(body)
	if !hmac.Equal(got, mac.Sum(nil)) {
		return ErrInvalidSignature
	}

	return nil
}

// secureEqual compares two strings in constant time, whatever their lengths.
func secureEqual(a, b string) bool {
	ha, hb := sha256.Sum256([]byte(a)), sha256.Sum256([]byte(b))

	return subtle.ConstantTimeCompare(ha[:], hb[:]) == 1
}

// Webhook is a notification Meta posts to your webhook URL.
type Webhook struct {
	// Object is "whatsapp_business_account".
	Object string `json:"object"`
	// Entry lists one entry per WhatsApp Business Account.
	Entry []WebhookEntry `json:"entry"`
}

// WebhookEntry is one WhatsApp Business Account's part of a notification.
type WebhookEntry struct {
	// ID is the WhatsApp Business Account id.
	ID string `json:"id"`
	// Changes lists the changed fields.
	Changes []WebhookChange `json:"changes"`
}

// WebhookChange is one changed field, usually "messages".
type WebhookChange struct {
	// Field is the subscribed webhook field, for example "messages".
	Field string `json:"field"`
	// Value holds the payload of the field.
	Value WebhookValue `json:"value"`
}

// WebhookValue is the payload of a change.
type WebhookValue struct {
	// MessagingProduct is "whatsapp".
	MessagingProduct string `json:"messaging_product"`
	// Metadata identifies the business phone number that was addressed.
	Metadata WebhookMetadata `json:"metadata"`
	// Contacts holds the profiles of the senders of Messages.
	Contacts []WebhookContact `json:"contacts"`
	// Messages holds inbound messages from customers.
	Messages []WebhookMessage `json:"messages"`
	// Statuses holds delivery updates for outbound messages.
	Statuses []WebhookStatus `json:"statuses"`
	// Errors holds errors that concern the change as a whole.
	Errors []WebhookError `json:"errors"`
}

// WebhookMetadata identifies the business phone number of a change.
type WebhookMetadata struct {
	// DisplayPhoneNumber is the business number as shown, without a plus sign.
	DisplayPhoneNumber string `json:"display_phone_number"`
	// PhoneNumberID is the id Config.PhoneNumberID holds.
	PhoneNumberID string `json:"phone_number_id"`
}

// WebhookContact is the profile of a customer.
type WebhookContact struct {
	// WaID is the customer's WhatsApp id, which is their phone number.
	WaID string `json:"wa_id"`
	// Profile holds the profile name.
	Profile struct {
		// Name is the customer's WhatsApp profile name.
		Name string `json:"name"`
	} `json:"profile"`
}

// WebhookMessage is one inbound message. Type says which content field is set.
type WebhookMessage struct {
	// ID is the message id, for example "wamid.HBgM...". Pass it to MarkAsRead.
	ID string `json:"id"`
	// From is the sender's WhatsApp id (phone number).
	From string `json:"from"`
	// Timestamp is Unix seconds as Meta sends it; see Time.
	Timestamp string `json:"timestamp"`
	// Type is text, image, document, audio, video, sticker, location, button,
	// interactive, reaction, order, contacts, system, unsupported, and so on.
	Type string `json:"type"`
	// Text is set when Type is "text".
	Text *TextContent `json:"text,omitempty"`
	// Image is set when Type is "image".
	Image *MediaContent `json:"image,omitempty"`
	// Document is set when Type is "document".
	Document *MediaContent `json:"document,omitempty"`
	// Audio is set when Type is "audio".
	Audio *MediaContent `json:"audio,omitempty"`
	// Video is set when Type is "video".
	Video *MediaContent `json:"video,omitempty"`
	// Sticker is set when Type is "sticker".
	Sticker *MediaContent `json:"sticker,omitempty"`
	// Location is set when Type is "location".
	Location *LocationContent `json:"location,omitempty"`
	// Button is set when Type is "button" (a quick reply button of a template).
	Button *ButtonContent `json:"button,omitempty"`
	// Interactive is set when Type is "interactive" (a reply to a button or list message).
	Interactive *InteractiveContent `json:"interactive,omitempty"`
	// Reaction is set when Type is "reaction".
	Reaction *ReactionContent `json:"reaction,omitempty"`
	// Context is set when the message replies to or forwards another one.
	Context *MessageContext `json:"context,omitempty"`
	// Errors is set when Type is "unsupported".
	Errors []WebhookError `json:"errors,omitempty"`
}

// Time returns Timestamp as a time, or the zero time when it is not a number.
func (m WebhookMessage) Time() time.Time { return parseUnix(m.Timestamp) }

// Content returns the text a person wrote or chose: the text body, a media
// caption, a button text, or an interactive reply title. It is "" otherwise.
func (m WebhookMessage) Content() string {
	switch {
	case m.Text != nil:
		return m.Text.Body
	case m.Button != nil:
		return m.Button.Text
	case m.Interactive != nil && m.Interactive.ButtonReply != nil:
		return m.Interactive.ButtonReply.Title
	case m.Interactive != nil && m.Interactive.ListReply != nil:
		return m.Interactive.ListReply.Title
	}
	for _, media := range []*MediaContent{m.Image, m.Document, m.Video} {
		if media != nil {
			return media.Caption
		}
	}

	return ""
}

// Media returns the media content of an image, document, audio, video or
// sticker message, or nil. Download it with its ID through the Graph API.
func (m WebhookMessage) Media() *MediaContent {
	for _, media := range []*MediaContent{m.Image, m.Document, m.Audio, m.Video, m.Sticker} {
		if media != nil {
			return media
		}
	}

	return nil
}

// TextContent is the body of a text message.
type TextContent struct {
	// Body is the message text.
	Body string `json:"body"`
}

// MediaContent describes an image, document, audio, video or sticker.
type MediaContent struct {
	// ID is the media id, used to look up and download the file.
	ID string `json:"id"`
	// MimeType is the media type, for example "image/jpeg".
	MimeType string `json:"mime_type"`
	// SHA256 is the checksum of the file.
	SHA256 string `json:"sha256,omitempty"`
	// Caption is the caption of an image, document or video.
	Caption string `json:"caption,omitempty"`
	// Filename is the name of a document.
	Filename string `json:"filename,omitempty"`
	// Voice is true for a voice note (audio).
	Voice bool `json:"voice,omitempty"`
	// Animated is true for an animated sticker.
	Animated bool `json:"animated,omitempty"`
}

// LocationContent is a shared location.
type LocationContent struct {
	// Latitude is the latitude in degrees.
	Latitude float64 `json:"latitude"`
	// Longitude is the longitude in degrees.
	Longitude float64 `json:"longitude"`
	// Name is the place name, when given.
	Name string `json:"name,omitempty"`
	// Address is the place address, when given.
	Address string `json:"address,omitempty"`
}

// ButtonContent is a tap on a quick reply button of a template message.
type ButtonContent struct {
	// Payload is the payload the template defined for the button.
	Payload string `json:"payload"`
	// Text is the button label.
	Text string `json:"text"`
}

// InteractiveContent is a reply to an interactive (button or list) message.
type InteractiveContent struct {
	// Type is "button_reply" or "list_reply".
	Type string `json:"type"`
	// ButtonReply is set for a reply button tap.
	ButtonReply *InteractiveReply `json:"button_reply,omitempty"`
	// ListReply is set for a list row choice.
	ListReply *InteractiveReply `json:"list_reply,omitempty"`
}

// InteractiveReply is the button or list row the customer chose.
type InteractiveReply struct {
	// ID is the id you gave the button or row.
	ID string `json:"id"`
	// Title is its label.
	Title string `json:"title"`
	// Description is the row description (list replies only).
	Description string `json:"description,omitempty"`
}

// ReactionContent is an emoji reaction to a message.
type ReactionContent struct {
	// MessageID is the id of the message reacted to.
	MessageID string `json:"message_id"`
	// Emoji is the emoji; it is empty when the reaction was removed.
	Emoji string `json:"emoji"`
}

// MessageContext links a message to another one.
type MessageContext struct {
	// ID is the id of the message replied to.
	ID string `json:"id,omitempty"`
	// From is the sender of that message.
	From string `json:"from,omitempty"`
	// Forwarded is true for a forwarded message.
	Forwarded bool `json:"forwarded,omitempty"`
	// FrequentlyForwarded is true for a message forwarded many times.
	FrequentlyForwarded bool `json:"frequently_forwarded,omitempty"`
}

// WebhookStatus is a delivery update for a message you sent.
type WebhookStatus struct {
	// ID is the id of the sent message (SendReceipt.MessageID).
	ID string `json:"id"`
	// Status is StatusSent, StatusDelivered, StatusRead or StatusFailed.
	Status string `json:"status"`
	// Timestamp is Unix seconds as Meta sends it; see Time.
	Timestamp string `json:"timestamp"`
	// RecipientID is the recipient's WhatsApp id (phone number).
	RecipientID string `json:"recipient_id"`
	// Conversation is the billing conversation, when Meta sends it.
	Conversation *Conversation `json:"conversation,omitempty"`
	// Pricing is the pricing information, when Meta sends it.
	Pricing *Pricing `json:"pricing,omitempty"`
	// Errors explains a failed status.
	Errors []WebhookError `json:"errors,omitempty"`
}

// Time returns Timestamp as a time, or the zero time when it is not a number.
func (s WebhookStatus) Time() time.Time { return parseUnix(s.Timestamp) }

// Conversation is the conversation a status belongs to.
type Conversation struct {
	// ID is the conversation id.
	ID string `json:"id"`
	// ExpirationTimestamp is Unix seconds when the window ends, when sent.
	ExpirationTimestamp string `json:"expiration_timestamp,omitempty"`
	// Origin holds the conversation category.
	Origin struct {
		// Type is the category, for example "service" or "marketing".
		Type string `json:"type"`
	} `json:"origin"`
}

// Pricing is the pricing information of a status.
type Pricing struct {
	// Billable is true when the message is charged.
	Billable bool `json:"billable"`
	// PricingModel is for example "CBP" or "PMP".
	PricingModel string `json:"pricing_model"`
	// Category is for example "service" or "marketing".
	Category string `json:"category"`
	// Type is the pricing type, for example "regular" or "free_customer_service".
	Type string `json:"type,omitempty"`
}

// WebhookError is an error object of a notification (a failed status, an
// unsupported message or a change). Its codes are the codes of APIError.
type WebhookError struct {
	// Code is Meta's error code.
	Code int `json:"code"`
	// Title is the short error title.
	Title string `json:"title"`
	// Message is the error message, when Meta sends one.
	Message string `json:"message,omitempty"`
	// Href points at the error documentation, when sent.
	Href string `json:"href,omitempty"`
	// ErrorData holds the details.
	ErrorData struct {
		// Details is the long error description.
		Details string `json:"details"`
	} `json:"error_data"`
}

// APIError returns the error as an *APIError, so that Permanent, Describe,
// the Is helpers and errors.Is with the category sentinels work on it. The
// description is the message, else the details, else the title.
func (e WebhookError) APIError() *APIError {
	text := e.Message
	if text == "" {
		text = e.ErrorData.Details
	}
	if text == "" {
		text = e.Title
	}

	return &APIError{Code: e.Code, Description: text}
}

// ParseWebhook decodes a notification body. Verify the signature first, with
// VerifySignature on the same bytes. Unknown fields are ignored, so new Meta
// fields never break parsing. A bad body returns ErrInvalidWebhook.
func ParseWebhook(body []byte) (Webhook, error) {
	var w Webhook
	if err := json.Unmarshal(body, &w); err != nil {
		return Webhook{}, fmt.Errorf("%w: %w", ErrInvalidWebhook, err)
	}

	return w, nil
}

// InboundMessage is a WebhookMessage together with the context of the change
// it came in.
type InboundMessage struct {
	WebhookMessage
	// PhoneNumberID is the business phone number id that received it.
	PhoneNumberID string
	// DisplayPhoneNumber is that number as shown.
	DisplayPhoneNumber string
	// ContactName is the sender's profile name, "" when unknown.
	ContactName string
}

// StatusUpdate is a WebhookStatus together with the context of the change it
// came in.
type StatusUpdate struct {
	WebhookStatus
	// PhoneNumberID is the business phone number id the message was sent from.
	PhoneNumberID string
	// DisplayPhoneNumber is that number as shown.
	DisplayPhoneNumber string
}

// Err returns the first error of a failed status as an *APIError, or nil when
// there is none. Meta's error codes match the ones the send methods return.
func (s StatusUpdate) Err() *APIError {
	if len(s.Errors) == 0 {
		return nil
	}

	return s.Errors[0].APIError()
}

// Messages returns every inbound message of the notification, in order, with
// the phone number id and the sender's profile name filled in.
func (w Webhook) Messages() []InboundMessage {
	var out []InboundMessage
	for _, entry := range w.Entry {
		for _, change := range entry.Changes {
			v := change.Value
			names := make(map[string]string, len(v.Contacts))
			for _, c := range v.Contacts {
				names[c.WaID] = c.Profile.Name
			}
			for _, m := range v.Messages {
				out = append(out, InboundMessage{
					WebhookMessage:     m,
					PhoneNumberID:      v.Metadata.PhoneNumberID,
					DisplayPhoneNumber: v.Metadata.DisplayPhoneNumber,
					ContactName:        names[m.From],
				})
			}
		}
	}

	return out
}

// Statuses returns every delivery update of the notification, in order.
func (w Webhook) Statuses() []StatusUpdate {
	var out []StatusUpdate
	for _, entry := range w.Entry {
		for _, change := range entry.Changes {
			v := change.Value
			for _, s := range v.Statuses {
				out = append(out, StatusUpdate{
					WebhookStatus:      s,
					PhoneNumberID:      v.Metadata.PhoneNumberID,
					DisplayPhoneNumber: v.Metadata.DisplayPhoneNumber,
				})
			}
		}
	}

	return out
}

func parseUnix(s string) time.Time {
	secs, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return time.Time{}
	}

	return time.Unix(secs, 0).UTC()
}

// MarkAsRead tells WhatsApp that you read an inbound message, which shows the
// blue ticks to the customer. messageID is WebhookMessage.ID. It returns
// ErrMissingMessageID for a blank id and *APIError when Meta refuses.
func (c *Client) MarkAsRead(ctx context.Context, messageID string) error {
	messageID = strings.TrimSpace(messageID)
	if messageID == "" {
		return ErrMissingMessageID
	}
	c.debug(ctx, "marking message as read")

	_, err := c.Request(ctx, http.MethodPost, c.messagesEndpoint(), map[string]any{
		"messaging_product": "whatsapp",
		"status":            "read",
		"message_id":        messageID,
	})

	return err
}

// WebhookConfig holds the secrets of the webhook handler.
type WebhookConfig struct {
	// VerifyToken is the string you typed as the verify token in the Meta app
	// dashboard (WHATSAPP_VERIFY_TOKEN). Required for the GET handshake.
	VerifyToken string
	// AppSecret is the app secret of the Meta app (WHATSAPP_APP_SECRET). It
	// signs every notification. Required for POST.
	AppSecret string
}

// String redacts both secrets.
func (c WebhookConfig) String() string {
	return fmt.Sprintf("whatsapp.WebhookConfig{VerifyToken:%s AppSecret:%s}", mask(c.VerifyToken), mask(c.AppSecret))
}

// GoString makes %#v redact the secrets too.
func (c WebhookConfig) GoString() string { return c.String() }

func mask(secret string) string {
	if secret == "" {
		return "<unset>"
	}

	return "<redacted>"
}

// WebhookOption customizes the handler built by NewWebhookHandler.
type WebhookOption func(*webhookHandler)

// WithMaxBodyBytes sets the largest body the handler reads; a bigger one is
// answered with 413. The default is DefaultMaxWebhookBytes.
func WithMaxBodyBytes(n int64) WebhookOption {
	return func(h *webhookHandler) { h.maxBody = n }
}

// WithWebhookLogger makes the handler log refused requests and callback
// errors. Bodies and secrets are never logged.
func WithWebhookLogger(l *slog.Logger) WebhookOption {
	return func(h *webhookHandler) { h.logger = l }
}

type webhookHandler struct {
	cfg     WebhookConfig
	fn      func(ctx context.Context, w Webhook) error
	maxBody int64
	logger  *slog.Logger
}

// NewWebhookHandler returns an http.Handler for your Meta webhook URL.
//
// GET answers the verification handshake: 200 with the challenge as text, 403
// for a wrong token, 400 for a malformed request. POST reads the body (413
// above the size limit), verifies X-Hub-Signature-256 (401), parses it (400)
// and calls fn. When fn returns an error the handler answers 500 so that Meta
// retries the delivery; otherwise it answers 200. Other methods get 405. A
// missing VerifyToken or AppSecret is a server misconfiguration and answers
// 500, never success. fn may be nil to only acknowledge notifications.
func NewWebhookHandler(cfg WebhookConfig, fn func(ctx context.Context, w Webhook) error, opts ...WebhookOption) http.Handler {
	h := &webhookHandler{cfg: cfg, fn: fn, maxBody: DefaultMaxWebhookBytes}
	for _, opt := range opts {
		opt(h)
	}

	return h
}

func (h *webhookHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		h.verify(w, r)
	case http.MethodPost:
		h.receive(w, r)
	default:
		w.Header().Set("Allow", "GET, POST")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (h *webhookHandler) verify(w http.ResponseWriter, r *http.Request) {
	challenge, err := VerifyChallenge(r.URL.Query(), h.cfg.VerifyToken)
	if err != nil {
		h.log(r.Context(), "webhook verification refused", err)
		switch {
		case errors.Is(err, ErrInvalidVerifyToken):
			http.Error(w, "forbidden", http.StatusForbidden)
		case errors.Is(err, ErrInvalidVerifyRequest):
			http.Error(w, "bad request", http.StatusBadRequest)
		default:
			http.Error(w, "webhook is not configured", http.StatusInternalServerError)
		}

		return
	}

	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = io.WriteString(w, challenge)
}

func (h *webhookHandler) receive(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, h.maxBody))
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			http.Error(w, "payload too large", http.StatusRequestEntityTooLarge)
		} else {
			http.Error(w, "bad request", http.StatusBadRequest)
		}

		return
	}

	if err := VerifySignature(body, r.Header.Get(SignatureHeader), h.cfg.AppSecret); err != nil {
		h.log(ctx, "webhook signature refused", err)
		if errors.Is(err, ErrMissingAppSecret) {
			http.Error(w, "webhook is not configured", http.StatusInternalServerError)
		} else {
			http.Error(w, "invalid signature", http.StatusUnauthorized)
		}

		return
	}

	hook, err := ParseWebhook(body)
	if err != nil {
		h.log(ctx, "webhook payload refused", err)
		http.Error(w, "bad request", http.StatusBadRequest)

		return
	}

	if h.fn != nil {
		if err := h.fn(ctx, hook); err != nil {
			h.log(ctx, "webhook callback failed", err)
			http.Error(w, "internal error", http.StatusInternalServerError)

			return
		}
	}

	w.WriteHeader(http.StatusOK)
}

func (h *webhookHandler) log(ctx context.Context, msg string, err error) {
	if h.logger != nil {
		h.logger.WarnContext(ctx, "[whatsapp] "+msg, "error", err)
	}
}
