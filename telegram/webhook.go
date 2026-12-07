package telegram

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
)

// SecretTokenHeader is the request header in which Telegram sends the secret
// token given to SetWebhook.
const SecretTokenHeader = "X-Telegram-Bot-Api-Secret-Token"

// DefaultMaxBodyBytes is the largest update body ParseUpdate and the webhook
// handler read unless told otherwise (1 MiB; real updates are a few KiB).
const DefaultMaxBodyBytes int64 = 1 << 20

// Webhook errors. Like the other local errors they are permanent.
const (
	// ErrMissingSecret means no webhook secret token is configured. Webhook
	// verification refuses to run without one, because an unverified endpoint
	// accepts forged updates from anyone who knows its URL.
	ErrMissingSecret sentinel = "telegram: webhook secret token is not configured, set TELEGRAM_WEBHOOK_SECRET in your .env file"
	// ErrInvalidSecretToken means the secret token header is missing or does not match.
	ErrInvalidSecretToken sentinel = "telegram: invalid webhook secret token"
	// ErrInvalidSecret means a secret token that Telegram would refuse: it must
	// be 1 to 256 characters of A-Z, a-z, 0-9, _ and -.
	ErrInvalidSecret sentinel = "telegram: the webhook secret token must be 1 to 256 characters of A-Z, a-z, 0-9, _ and -"
	// ErrMissingWebhookURL means SetWebhook was called without a URL.
	ErrMissingWebhookURL sentinel = "telegram: the webhook needs an HTTPS URL"
	// ErrMissingCallbackID means AnswerCallbackQuery was called without a callback query id.
	ErrMissingCallbackID sentinel = "telegram: the callback answer needs the callback query id"
	// ErrInvalidUpdate means the body is not a Telegram update (bad JSON or no update_id).
	ErrInvalidUpdate sentinel = "telegram: the body is not a valid update"
	// ErrBodyTooLarge means the update body is over the size limit.
	ErrBodyTooLarge sentinel = "telegram: the update body is too large"
)

// WebhookConfig is the setWebhook request. Only URL is required.
type WebhookConfig struct {
	// URL is the HTTPS endpoint Telegram posts updates to. Required.
	URL string `json:"url"`
	// SecretToken is sent back in the X-Telegram-Bot-Api-Secret-Token header
	// of every update, so the endpoint can tell Telegram from anyone else.
	// 1 to 256 characters of A-Z, a-z, 0-9, _ and -. Strongly recommended.
	SecretToken string `json:"secret_token,omitempty"`
	// AllowedUpdates lists the update types to receive, for example
	// "message" and "callback_query". Empty keeps the current setting.
	AllowedUpdates []string `json:"allowed_updates,omitempty"`
	// MaxConnections is the most simultaneous connections Telegram opens, 1 to 100. Zero means Telegram's default (40).
	MaxConnections int `json:"max_connections,omitempty"`
	// DropPendingUpdates discards the updates queued so far.
	DropPendingUpdates bool `json:"drop_pending_updates,omitempty"`
	// IPAddress is a fixed IP for Telegram to use instead of resolving the host.
	IPAddress string `json:"ip_address,omitempty"`
}

// Validate checks the URL and the secret token. The error wraps
// ErrMissingWebhookURL or ErrInvalidSecret.
func (w WebhookConfig) Validate() error {
	if strings.TrimSpace(w.URL) == "" {
		return ErrMissingWebhookURL
	}
	if w.SecretToken != "" && !validSecret(w.SecretToken) {
		return ErrInvalidSecret
	}

	return nil
}

func validSecret(s string) bool {
	if len(s) == 0 || len(s) > 256 {
		return false
	}
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '_', r == '-':
		default:
			return false
		}
	}

	return true
}

// WebhookInfo is the getWebhookInfo answer.
type WebhookInfo struct {
	// URL is the webhook URL, empty when none is set (long polling).
	URL string `json:"url"`
	// HasCustomCertificate reports a self-signed certificate was given.
	HasCustomCertificate bool `json:"has_custom_certificate"`
	// PendingUpdateCount is the number of updates waiting for delivery.
	PendingUpdateCount int `json:"pending_update_count"`
	// IPAddress is the fixed IP in use, if any.
	IPAddress string `json:"ip_address,omitempty"`
	// LastErrorDate is the Unix time of the last delivery error, zero if none.
	LastErrorDate int64 `json:"last_error_date,omitempty"`
	// LastErrorMessage describes the last delivery error.
	LastErrorMessage string `json:"last_error_message,omitempty"`
	// LastSynchronizationErrorDate is the Unix time of the last failure to synchronize updates.
	LastSynchronizationErrorDate int64 `json:"last_synchronization_error_date,omitempty"`
	// MaxConnections is the configured connection limit.
	MaxConnections int `json:"max_connections,omitempty"`
	// AllowedUpdates is the configured update type filter.
	AllowedUpdates []string `json:"allowed_updates,omitempty"`
}

// SetWebhook tells Telegram to post updates to cfg.URL (setWebhook).
func (c *Client) SetWebhook(ctx context.Context, cfg WebhookConfig) error {
	if err := cfg.Validate(); err != nil {
		return err
	}
	_, err := c.Request(ctx, "setWebhook", cfg)

	return err
}

// DeleteWebhook removes the webhook (deleteWebhook), for example to go back to
// long polling. dropPending also discards the updates not yet delivered.
func (c *Client) DeleteWebhook(ctx context.Context, dropPending bool) error {
	_, err := c.Request(ctx, "deleteWebhook", map[string]any{"drop_pending_updates": dropPending})

	return err
}

// GetWebhookInfo returns the current webhook status (getWebhookInfo).
func (c *Client) GetWebhookInfo(ctx context.Context) (WebhookInfo, error) {
	result, err := c.Request(ctx, "getWebhookInfo", nil)
	if err != nil {
		return WebhookInfo{}, err
	}

	var info WebhookInfo
	if err := json.Unmarshal(result, &info); err != nil {
		return WebhookInfo{}, &APIError{Method: "getWebhookInfo", Description: "Unexpected getWebhookInfo result: " + c.redact(err.Error())}
	}

	return info, nil
}

// CallbackAnswer is the answerCallbackQuery request.
type CallbackAnswer struct {
	// CallbackQueryID is the id of the CallbackQuery being answered. Required.
	CallbackQueryID string `json:"callback_query_id"`
	// Text is an optional notification, up to 200 characters.
	Text string `json:"text,omitempty"`
	// ShowAlert shows Text as an alert dialog instead of a toast.
	ShowAlert bool `json:"show_alert,omitempty"`
	// URL is an optional URL the client opens.
	URL string `json:"url,omitempty"`
	// CacheTime is how many seconds the client may cache the answer.
	CacheTime int `json:"cache_time,omitempty"`
}

// AnswerCallbackQuery answers the press of an inline callback button
// (answerCallbackQuery). Telegram shows a spinner on the button until it is answered.
func (c *Client) AnswerCallbackQuery(ctx context.Context, answer CallbackAnswer) error {
	if strings.TrimSpace(answer.CallbackQueryID) == "" {
		return ErrMissingCallbackID
	}
	_, err := c.Request(ctx, "answerCallbackQuery", answer)

	return err
}

// VerifySecretToken checks that r carries the secret token Telegram was given
// in SetWebhook, comparing in constant time. It returns ErrMissingSecret when
// secret is empty (verification is never skipped: configure a secret before
// serving a webhook) and ErrInvalidSecretToken when the header is absent or wrong.
func VerifySecretToken(r *http.Request, secret string) error {
	if secret == "" {
		return ErrMissingSecret
	}
	got := r.Header.Get(SecretTokenHeader)
	if subtle.ConstantTimeCompare([]byte(got), []byte(secret)) != 1 {
		return ErrInvalidSecretToken
	}

	return nil
}

// UpdateKind names which optional field of an Update is set.
type UpdateKind string

// Update kinds. UpdateUnknown is an update type this package does not model.
const (
	UpdateUnknown           UpdateKind = ""
	UpdateMessage           UpdateKind = "message"
	UpdateEditedMessage     UpdateKind = "edited_message"
	UpdateChannelPost       UpdateKind = "channel_post"
	UpdateEditedChannelPost UpdateKind = "edited_channel_post"
	UpdateCallbackQuery     UpdateKind = "callback_query"
	UpdateMyChatMember      UpdateKind = "my_chat_member"
)

// Update is one incoming update. Exactly one optional field is set. Fields
// Telegram sends that are not modeled here are ignored.
type Update struct {
	// UpdateID is the update's sequence number.
	UpdateID int64 `json:"update_id"`
	// Message is a new message.
	Message *IncomingMessage `json:"message,omitempty"`
	// EditedMessage is a message that was edited.
	EditedMessage *IncomingMessage `json:"edited_message,omitempty"`
	// ChannelPost is a new channel post.
	ChannelPost *IncomingMessage `json:"channel_post,omitempty"`
	// EditedChannelPost is an edited channel post.
	EditedChannelPost *IncomingMessage `json:"edited_channel_post,omitempty"`
	// CallbackQuery is an inline callback button press.
	CallbackQuery *CallbackQuery `json:"callback_query,omitempty"`
	// MyChatMember is a change of the bot's own membership of a chat.
	MyChatMember *ChatMemberUpdated `json:"my_chat_member,omitempty"`
}

// Kind reports which field of u is set.
func (u Update) Kind() UpdateKind {
	switch {
	case u.Message != nil:
		return UpdateMessage
	case u.EditedMessage != nil:
		return UpdateEditedMessage
	case u.ChannelPost != nil:
		return UpdateChannelPost
	case u.EditedChannelPost != nil:
		return UpdateEditedChannelPost
	case u.CallbackQuery != nil:
		return UpdateCallbackQuery
	case u.MyChatMember != nil:
		return UpdateMyChatMember
	}

	return UpdateUnknown
}

// ChatID returns the id of the chat the update belongs to, and false when the
// update has none (an unknown kind, or a callback from an inline message).
func (u Update) ChatID() (int64, bool) {
	var chat *Chat
	switch {
	case u.Message != nil:
		chat = u.Message.Chat
	case u.EditedMessage != nil:
		chat = u.EditedMessage.Chat
	case u.ChannelPost != nil:
		chat = u.ChannelPost.Chat
	case u.EditedChannelPost != nil:
		chat = u.EditedChannelPost.Chat
	case u.CallbackQuery != nil && u.CallbackQuery.Message != nil:
		chat = u.CallbackQuery.Message.Chat
	case u.MyChatMember != nil:
		chat = u.MyChatMember.Chat
	}
	if chat == nil {
		return 0, false
	}

	return chat.ID, true
}

// IncomingMessage is a message received from Telegram (the Bot API Message
// object). It is named so to keep it apart from Message, the outgoing message.
type IncomingMessage struct {
	// MessageID is the id of the message in its chat.
	MessageID int64 `json:"message_id"`
	// From is the sender, absent for channel posts.
	From *User `json:"from,omitempty"`
	// Chat is the chat the message belongs to.
	Chat *Chat `json:"chat,omitempty"`
	// Date is the Unix time the message was sent.
	Date int64 `json:"date"`
	// Text is the text of a text message.
	Text string `json:"text,omitempty"`
	// Caption is the caption of a photo, document or other media.
	Caption string `json:"caption,omitempty"`
	// Entities are the entities (commands, links, mentions) in Text.
	Entities []MessageEntity `json:"entities,omitempty"`
	// Photo lists the sizes of a photo, smallest first.
	Photo []PhotoSize `json:"photo,omitempty"`
	// Document is a general file.
	Document *Document `json:"document,omitempty"`
	// ReplyToMessage is the message this one replies to.
	ReplyToMessage *IncomingMessage `json:"reply_to_message,omitempty"`
}

// User is a Telegram user or bot.
type User struct {
	// ID is the user's id.
	ID int64 `json:"id"`
	// IsBot reports a bot account.
	IsBot bool `json:"is_bot"`
	// FirstName is the first name.
	FirstName string `json:"first_name"`
	// LastName is the last name, if any.
	LastName string `json:"last_name,omitempty"`
	// Username is the username without the @, if any.
	Username string `json:"username,omitempty"`
	// LanguageCode is the IETF language tag of the user's client.
	LanguageCode string `json:"language_code,omitempty"`
}

// Chat is a chat: private, group, supergroup or channel.
type Chat struct {
	// ID is the chat id; groups and channels are negative.
	ID int64 `json:"id"`
	// Type is "private", "group", "supergroup" or "channel".
	Type string `json:"type"`
	// Title is the title of a group, supergroup or channel.
	Title string `json:"title,omitempty"`
	// Username is the public username, if any.
	Username string `json:"username,omitempty"`
	// FirstName is the other party of a private chat.
	FirstName string `json:"first_name,omitempty"`
	// LastName is the other party's last name.
	LastName string `json:"last_name,omitempty"`
}

// MessageEntity is a piece of special text, such as a bot command.
type MessageEntity struct {
	// Type is for example "bot_command", "mention", "url" or "bold".
	Type string `json:"type"`
	// Offset is the start in UTF-16 code units.
	Offset int `json:"offset"`
	// Length is the length in UTF-16 code units.
	Length int `json:"length"`
	// URL is the target of a "text_link" entity.
	URL string `json:"url,omitempty"`
}

// PhotoSize is one size of a photo.
type PhotoSize struct {
	// FileID identifies the file for sendPhoto and getFile.
	FileID string `json:"file_id"`
	// FileUniqueID is stable across bots and cannot be used to download.
	FileUniqueID string `json:"file_unique_id"`
	// Width in pixels.
	Width int `json:"width"`
	// Height in pixels.
	Height int `json:"height"`
	// FileSize in bytes, if known.
	FileSize int64 `json:"file_size,omitempty"`
}

// Document is a general file.
type Document struct {
	// FileID identifies the file for sendDocument and getFile.
	FileID string `json:"file_id"`
	// FileUniqueID is stable across bots and cannot be used to download.
	FileUniqueID string `json:"file_unique_id"`
	// FileName is the original file name.
	FileName string `json:"file_name,omitempty"`
	// MimeType is the MIME type the sender gave.
	MimeType string `json:"mime_type,omitempty"`
	// FileSize in bytes, if known.
	FileSize int64 `json:"file_size,omitempty"`
}

// CallbackQuery is the press of an inline callback button. Answer it with
// Client.AnswerCallbackQuery.
type CallbackQuery struct {
	// ID is the query id to answer.
	ID string `json:"id"`
	// From is the user who pressed the button.
	From *User `json:"from,omitempty"`
	// Message is the message the button was attached to, absent for inline messages.
	Message *IncomingMessage `json:"message,omitempty"`
	// Data is the callback data of the button.
	Data string `json:"data,omitempty"`
}

// ChatMemberUpdated is a change of a chat member's status. In my_chat_member
// updates it describes the bot itself, for example being blocked or added to a group.
type ChatMemberUpdated struct {
	// Chat is the chat the change happened in.
	Chat *Chat `json:"chat,omitempty"`
	// From is the user who made the change.
	From *User `json:"from,omitempty"`
	// Date is the Unix time of the change.
	Date int64 `json:"date"`
	// OldChatMember is the membership before.
	OldChatMember *ChatMember `json:"old_chat_member,omitempty"`
	// NewChatMember is the membership after.
	NewChatMember *ChatMember `json:"new_chat_member,omitempty"`
}

// ChatMember is the minimal membership: the user and the status, for example
// "member", "administrator", "left" or "kicked".
type ChatMember struct {
	// Status is the member's status.
	Status string `json:"status"`
	// User is the member.
	User *User `json:"user,omitempty"`
}

// ParseUpdate decodes one update from r, reading at most DefaultMaxBodyBytes.
// Unknown fields are ignored. It returns ErrBodyTooLarge for a longer body and
// an error wrapping ErrInvalidUpdate for bad JSON or a missing update_id.
func ParseUpdate(r io.Reader) (Update, error) {
	return parseUpdate(r, DefaultMaxBodyBytes)
}

func parseUpdate(r io.Reader, limit int64) (Update, error) {
	data, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return Update{}, fmt.Errorf("telegram: reading update: %w", err)
	}
	if int64(len(data)) > limit {
		return Update{}, ErrBodyTooLarge
	}

	var u Update
	if err := json.Unmarshal(data, &u); err != nil {
		return Update{}, fmt.Errorf("%w: %w", ErrInvalidUpdate, err)
	}
	if u.UpdateID == 0 {
		return Update{}, fmt.Errorf("%w: missing update_id", ErrInvalidUpdate)
	}

	return u, nil
}

// WebhookOption customizes NewWebhookHandler.
type WebhookOption func(*webhookHandler)

// WithMaxBodyBytes sets the largest accepted body (default DefaultMaxBodyBytes).
// A larger body gets 413. Values below 1 keep the default.
func WithMaxBodyBytes(n int64) WebhookOption {
	return func(h *webhookHandler) {
		if n > 0 {
			h.maxBody = n
		}
	}
}

// WithInvalidSecretStatus sets the HTTP status for a missing or wrong secret
// token header (default 401), for example 403. Only 400 to 599 are accepted;
// any other value is ignored. An unconfigured secret stays 500.
func WithInvalidSecretStatus(code int) WebhookOption {
	return func(h *webhookHandler) {
		if code >= 400 && code <= 599 {
			h.invalidStatus = code
		}
	}
}

// WithInvalidSecretJSON answers a missing or wrong secret token with v encoded
// as JSON (Content-Type application/json) instead of the plain text
// "unauthorized". A nil v, or one that cannot be encoded, is ignored.
func WithInvalidSecretJSON(v any) WebhookOption {
	return func(h *webhookHandler) {
		if body, ok := encodeJSON(v); ok {
			h.invalidBody = body
		}
	}
}

// WithOKJSON gives the 200 answers v encoded as JSON (Content-Type
// application/json), for example map[string]bool{"ok": true}, instead of an
// empty body. A nil v, or one that cannot be encoded, is ignored.
func WithOKJSON(v any) WebhookOption {
	return func(h *webhookHandler) {
		if body, ok := encodeJSON(v); ok {
			h.okBody = body
		}
	}
}

// WithAcknowledgeFailures makes the handler answer 200 once the secret token
// is right, whatever happens next, so that Telegram never delivers the update
// again. An error from fn, a body over the size limit and a body that is not an
// update are logged (see WithWebhookLogger) and answered 200. Off by default.
//
// A wrong method (405), a missing or wrong secret token and an unconfigured
// secret (500) are refused as usual. A panic in fn is not recovered.
func WithAcknowledgeFailures() WebhookOption {
	return func(h *webhookHandler) { h.acknowledge = true }
}

// WithWebhookLogger sets the logger for failures that WithAcknowledgeFailures
// swallows. The default is slog.Default. The logs carry the update id and the
// error, never the request body, the secret token header, the configured
// secret or the bot token. A nil logger keeps the default.
func WithWebhookLogger(l *slog.Logger) WebhookOption {
	return func(h *webhookHandler) {
		if l != nil {
			h.logger = l
		}
	}
}

func encodeJSON(v any) ([]byte, bool) {
	if v == nil {
		return nil, false
	}
	body, err := json.Marshal(v)
	if err != nil {
		return nil, false
	}

	return body, true
}

type webhookHandler struct {
	secret        string
	fn            func(ctx context.Context, u Update) error
	maxBody       int64
	invalidStatus int
	invalidBody   []byte
	okBody        []byte
	acknowledge   bool
	logger        *slog.Logger
}

// NewWebhookHandler returns an http.Handler for Telegram's webhook calls. It
// answers 405 to anything but POST, 401 when the secret token header is wrong,
// 413 for an oversize body and 400 for a body that is not an update. Otherwise
// it calls fn with the request context: an error from fn is answered with 500,
// so that Telegram redelivers the update, and success with 200.
//
// The secret is always checked before the body is read or parsed, so a caller
// without it learns nothing about the body. The secret must be set: with an
// empty secret the handler answers every request with 500 and never calls fn,
// instead of running unverified. Telegram retries failed deliveries, so make fn
// idempotent (UpdateID is unique).
//
// The answers can be changed with WithInvalidSecretStatus,
// WithInvalidSecretJSON, WithOKJSON and WithAcknowledgeFailures; the defaults
// above apply without them.
func NewWebhookHandler(secret string, fn func(ctx context.Context, u Update) error, opts ...WebhookOption) http.Handler {
	h := &webhookHandler{secret: secret, fn: fn, maxBody: DefaultMaxBodyBytes, invalidStatus: http.StatusUnauthorized}
	for _, opt := range opts {
		opt(h)
	}

	return h
}

func (h *webhookHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)

		return
	}
	if err := VerifySecretToken(r, h.secret); err != nil {
		switch {
		case errors.Is(err, ErrMissingSecret):
			http.Error(w, "webhook secret is not configured", http.StatusInternalServerError)
		case h.invalidBody != nil:
			writeJSON(w, h.invalidStatus, h.invalidBody)
		default:
			http.Error(w, "unauthorized", h.invalidStatus)
		}

		return
	}

	update, err := parseUpdate(r.Body, h.maxBody)
	if err != nil {
		if h.acknowledge {
			h.log(r.Context(), slog.LevelWarn, "webhook body refused, answering 200", "reason", h.reason(err))
			h.ok(w)

			return
		}
		if errors.Is(err, ErrBodyTooLarge) {
			http.Error(w, "payload too large", http.StatusRequestEntityTooLarge)
		} else {
			http.Error(w, "bad request", http.StatusBadRequest)
		}

		return
	}
	if err := h.fn(r.Context(), update); err != nil {
		if h.acknowledge {
			h.log(r.Context(), slog.LevelError, "webhook update handler failed, answering 200",
				"update_id", update.UpdateID, "error", strings.ReplaceAll(err.Error(), h.secret, redacted))
			h.ok(w)

			return
		}
		http.Error(w, "update handler failed", http.StatusInternalServerError)

		return
	}

	h.ok(w)
}

// reason names why a body was refused without echoing any of it.
func (h *webhookHandler) reason(err error) string {
	if errors.Is(err, ErrBodyTooLarge) {
		return "body too large"
	}

	return "not a valid update"
}

func (h *webhookHandler) ok(w http.ResponseWriter) {
	if h.okBody != nil {
		writeJSON(w, http.StatusOK, h.okBody)

		return
	}
	w.WriteHeader(http.StatusOK)
}

func (h *webhookHandler) log(ctx context.Context, level slog.Level, msg string, args ...any) {
	logger := h.logger
	if logger == nil {
		logger = slog.Default()
	}
	logger.Log(ctx, level, "[telegram] "+msg, args...)
}

func writeJSON(w http.ResponseWriter, status int, body []byte) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(body)
}
