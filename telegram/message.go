package telegram

import (
	"fmt"
	"strconv"
	"strings"
)

// MaxTextChars is Telegram's limit for the text of one message, in characters.
const MaxTextChars = 4096

// ParseMode is how Telegram parses the message text.
type ParseMode string

// The parse modes Telegram knows.
const (
	// ParseModeHTML is "HTML".
	ParseModeHTML ParseMode = "HTML"
	// ParseModeMarkdown is the legacy "Markdown".
	ParseModeMarkdown ParseMode = "Markdown"
	// ParseModeMarkdownV2 is "MarkdownV2".
	ParseModeMarkdownV2 ParseMode = "MarkdownV2"
)

// ParseModeFrom reads HTML, Markdown or MarkdownV2 in any case. Other values,
// including the empty string, return an error wrapping ErrInvalidParseMode.
func ParseModeFrom(value string) (ParseMode, error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "html":
		return ParseModeHTML, nil
	case "markdown":
		return ParseModeMarkdown, nil
	case "markdownv2":
		return ParseModeMarkdownV2, nil
	}

	return "", fmt.Errorf("%w: %q", ErrInvalidParseMode, value)
}

// Button is one inline keyboard button: either a URL button or a callback button.
type Button struct {
	// Text is the label shown on the button. Required.
	Text string `json:"text"`
	// URL is opened when the button is pressed.
	URL string `json:"url,omitempty"`
	// CallbackData is sent back to the bot when the button is pressed.
	CallbackData string `json:"callback_data,omitempty"`
}

// URLButton returns a button that opens a URL.
func URLButton(text, url string) Button { return Button{Text: text, URL: url} }

// CallbackButton returns a button that sends callback data to the bot.
func CallbackButton(text, data string) Button { return Button{Text: text, CallbackData: data} }

func (b Button) validate() error {
	if strings.TrimSpace(b.Text) == "" || (b.URL == "") == (b.CallbackData == "") {
		return ErrInvalidButton
	}

	return nil
}

// Message is one Telegram text message. It round-trips through JSON, so it can
// be queued. Build it as a literal or with NewMessage and the chain methods,
// which return modified copies.
type Message struct {
	// Text is the message body, 1 to MaxTextChars characters. Required.
	Text string `json:"text"`
	// ParseMode overrides the configured default parse mode.
	ParseMode ParseMode `json:"parse_mode,omitempty"`
	// DisablePreview turns link previews on or off for this message. Nil
	// means the configured default; an explicit false overrides
	// TELEGRAM_DISABLE_PREVIEW=true.
	DisablePreview *bool `json:"disable_web_page_preview,omitempty"`
	// Silent sends without a notification sound. Nil means the configured
	// default; an explicit false overrides TELEGRAM_DISABLE_NOTIFICATION=true.
	Silent *bool `json:"disable_notification,omitempty"`
	// To overrides the recipient: a chat id, a negative group id or
	// @channelname. The Laravel Go channel uses it in preference to the notifiable's chat.
	To string `json:"to,omitempty"`
	// Keyboard is the inline keyboard, one slice per row.
	Keyboard [][]Button `json:"inline_keyboard,omitempty"`
}

// NewMessage returns a message with the given text.
func NewMessage(text string) Message { return Message{Text: text} }

// WithText sets the text.
func (m Message) WithText(text string) Message { m.Text = text; return m }

// WithParseMode sets the parse mode.
func (m Message) WithParseMode(mode ParseMode) Message { m.ParseMode = mode; return m }

// HTML selects HTML parse mode.
func (m Message) HTML() Message { return m.WithParseMode(ParseModeHTML) }

// Markdown selects the legacy Markdown parse mode.
func (m Message) Markdown() Message { return m.WithParseMode(ParseModeMarkdown) }

// MarkdownV2 selects MarkdownV2 parse mode.
func (m Message) MarkdownV2() Message { return m.WithParseMode(ParseModeMarkdownV2) }

// WithDisablePreview turns link previews off (true) or explicitly on (false).
func (m Message) WithDisablePreview(disable bool) Message { m.DisablePreview = &disable; return m }

// WithSilent sends without notification sound (true) or explicitly with (false).
func (m Message) WithSilent(silent bool) Message { m.Silent = &silent; return m }

// WithTo sets the recipient override.
func (m Message) WithTo(chat string) Message { m.To = chat; return m }

// WithButton adds a URL button in a new row.
func (m Message) WithButton(text, url string) Message { return m.WithButtonRow(URLButton(text, url)) }

// WithCallbackButton adds a callback button in a new row.
func (m Message) WithCallbackButton(text, data string) Message {
	return m.WithButtonRow(CallbackButton(text, data))
}

// WithButtonRow adds several buttons in one new row.
func (m Message) WithButtonRow(buttons ...Button) Message {
	rows := make([][]Button, len(m.Keyboard), len(m.Keyboard)+1)
	copy(rows, m.Keyboard)
	m.Keyboard = append(rows, append([]Button(nil), buttons...))

	return m
}

// Validate checks what can be checked without the client: non-empty text
// within MaxTextChars, a known parse mode and well-formed buttons.
func (m Message) Validate() error {
	if strings.TrimSpace(m.Text) == "" {
		return ErrEmptyMessage
	}
	if n := len([]rune(m.Text)); n > MaxTextChars {
		return fmt.Errorf("%w: %d characters, at most %d", ErrMessageTooLong, n, MaxTextChars)
	}
	if m.ParseMode != "" {
		if _, err := ParseModeFrom(string(m.ParseMode)); err != nil {
			return err
		}
	}
	for _, row := range m.Keyboard {
		for _, b := range row {
			if err := b.validate(); err != nil {
				return err
			}
		}
	}

	return nil
}

// Payload returns the sendMessage parameters this message sets, without chat_id
// and without the configured defaults.
func (m Message) Payload() map[string]any {
	payload := map[string]any{"text": m.Text}
	if m.ParseMode != "" {
		payload["parse_mode"] = string(m.ParseMode)
	}
	if m.DisablePreview != nil {
		payload["disable_web_page_preview"] = *m.DisablePreview
	}
	if m.Silent != nil {
		payload["disable_notification"] = *m.Silent
	}
	if len(m.Keyboard) > 0 {
		payload["reply_markup"] = map[string]any{"inline_keyboard": m.Keyboard}
	}

	return payload
}

// chatValue renders a chat reference for a request body. A plain integer
// (including negative group ids) is sent as a JSON number, anything else
// (@channelname) as a string, like the Rust crate.
func chatValue(chat string) any {
	chat = strings.TrimSpace(chat)
	if id, err := strconv.ParseInt(chat, 10, 64); err == nil {
		return id
	}

	return chat
}
