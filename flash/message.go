package flash

// SessionKey is the key under which messages wait in a session. It is the key
// laracasts/flash uses.
const SessionKey = "flash_notification"

// DefaultOverlayTitle is the title of an overlay that was given none.
const DefaultOverlayTitle = "Notice"

// Level is the level of a message. It becomes the alert-{level} Bootstrap
// class. laracasts/flash takes any string, so any Level value works for a
// theme with its own alert-* classes.
type Level string

// The Bootstrap alert contexts.
const (
	// LevelInfo is the default level.
	LevelInfo Level = "info"
	// LevelSuccess is what Notifier.Success flashes.
	LevelSuccess Level = "success"
	// LevelWarning is what Notifier.Warning flashes.
	LevelWarning Level = "warning"
	// LevelDanger is what Notifier.Error flashes, as in the PHP package.
	LevelDanger Level = "danger"
)

// Message is one flash notification. The fields are those of the PHP object;
// the JSON names are the same, so a stored message can be read by a template
// or a script as it is.
type Message struct {
	// Message is the body.
	Message string `json:"message"`
	// Level is the level, info by default.
	Level Level `json:"level"`
	// Title is the title of an overlay. Empty for an ordinary alert.
	Title string `json:"title,omitempty"`
	// Important gives the alert a close button, so it stays until dismissed.
	Important bool `json:"important"`
	// Overlay shows the message as a modal.
	Overlay bool `json:"overlay"`
	// HTML marks Message as trusted HTML that is printed as it is. The PHP view
	// prints every message unescaped; here the default is to escape. Never set
	// it for user input.
	HTML bool `json:"html,omitempty"`
}

// NewMessage returns an info message.
func NewMessage(text string) Message {
	return Message{Message: text, Level: LevelInfo}
}

// NewOverlay returns an overlay message with a title. An empty title becomes
// [DefaultOverlayTitle].
func NewOverlay(text, title string) Message {
	return NewMessage(text).AsOverlay(title)
}

// WithLevel returns the message with another level.
func (m Message) WithLevel(level Level) Message {
	m.Level = level

	return m
}

// WithTitle returns the message with a title.
func (m Message) WithTitle(title string) Message {
	m.Title = title

	return m
}

// AsImportant returns the message with a close button.
func (m Message) AsImportant() Message {
	m.Important = true

	return m
}

// AsOverlay returns the message as an overlay modal with a title. An empty
// title becomes [DefaultOverlayTitle].
func (m Message) AsOverlay(title string) Message {
	if title == "" {
		title = DefaultOverlayTitle
	}
	m.Overlay = true
	m.Title = title

	return m
}

// AsHTML returns the message marked as trusted HTML, printed without
// escaping. Never use it for user input.
func (m Message) AsHTML() Message {
	m.HTML = true

	return m
}

// OverlayTitle returns the title of an overlay, [DefaultOverlayTitle] when it
// has none.
func (m Message) OverlayTitle() string {
	if m.Title == "" {
		return DefaultOverlayTitle
	}

	return m.Title
}
