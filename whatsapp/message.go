package whatsapp

import (
	"fmt"
	"strings"
)

// MaxTextChars is WhatsApp's limit for the body of a text message.
const MaxTextChars = 4096

// Component is one header, body or button object of a template, in the shape
// the Cloud API expects, for example
// {"type": "body", "parameters": [{"type": "text", "text": "#1234"}]}.
type Component map[string]any

// BodyComponent builds a template body component with text parameters.
func BodyComponent(texts ...string) Component {
	params := make([]any, len(texts))
	for i, text := range texts {
		params[i] = map[string]any{"type": "text", "text": text}
	}

	return Component{"type": "body", "parameters": params}
}

// Template names an approved template message.
//
// WhatsApp requires templates outside the 24-hour customer service window
// and for business-initiated conversations.
type Template struct {
	// Name is the approved template name. Required.
	Name string `json:"name"`
	// Language is the template language code (en, tr, en_US). Required.
	Language string `json:"language"`
	// Components are the header, body and button parameters. Optional.
	Components []Component `json:"components,omitempty"`
}

// Message is one WhatsApp message: free-form text, or an approved template
// when Template is set. It round-trips through JSON, so it can be queued.
type Message struct {
	// Text is the message body of a text message.
	Text string `json:"text,omitempty"`
	// To overrides the recipient. The Laravel Go channel prefers it to the
	// notifiable's number.
	To string `json:"to,omitempty"`
	// NoPreview turns link previews off. WhatsApp shows previews only when
	// they are on, which is the default for a Message.
	NoPreview bool `json:"no_preview,omitempty"`
	// Template, when set, makes this a template message and Text is ignored.
	Template *Template `json:"template,omitempty"`
}

// NewTextMessage returns a text message with link previews on.
func NewTextMessage(text string) Message { return Message{Text: text} }

// NewTemplateMessage returns a template message.
func NewTemplateMessage(name, language string, components ...Component) Message {
	return Message{Template: &Template{Name: name, Language: language, Components: components}}
}

// IsTemplate reports whether this is a template message.
func (m Message) IsTemplate() bool { return m.Template != nil }

// Validate checks what can be checked without the client: a template needs a
// name and a language; a text message needs non-empty text within
// MaxTextChars. It does not check the recipient.
func (m Message) Validate() error {
	if m.Template != nil {
		if strings.TrimSpace(m.Template.Name) == "" || strings.TrimSpace(m.Template.Language) == "" {
			return ErrInvalidTemplate
		}

		return nil
	}
	if strings.TrimSpace(m.Text) == "" {
		return ErrEmptyMessage
	}
	if len([]rune(m.Text)) > MaxTextChars {
		return fmt.Errorf("%w: at most %d characters", ErrMessageTooLong, MaxTextChars)
	}

	return nil
}

// payload builds the Cloud API request body for the given recipient.
func (m Message) payload(to string) map[string]any {
	body := map[string]any{
		"messaging_product": "whatsapp",
		"recipient_type":    "individual",
		"to":                to,
	}

	if m.Template != nil {
		body["type"] = "template"
		body["template"] = templatePayload(*m.Template)

		return body
	}

	body["type"] = "text"
	body["text"] = map[string]any{"body": m.Text, "preview_url": !m.NoPreview}

	return body
}

func templatePayload(t Template) map[string]any {
	template := map[string]any{
		"name":     t.Name,
		"language": map[string]any{"code": t.Language},
	}
	if len(t.Components) > 0 {
		template["components"] = t.Components
	}

	return template
}
