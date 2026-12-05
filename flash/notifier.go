package flash

import "sync"

// Notifier collects the flash messages of a request and hands them to a
// [Store], the counterpart of Laracasts\Flash\FlashNotifier.
//
// Every call writes the whole list through to the store, as the PHP notifier
// does, so there is nothing to commit. A notifier starts with the messages
// already flashed during this request, so two notifiers over the same store
// add to one list instead of overwriting each other.
//
// The adding methods (Message, Info, Success, Warning, Error, Overlay, Add)
// start a new message. The modifiers (Level, Title, Important, AsOverlay,
// AsHTML) change the most recently added one, like flash('Message')->important()
// in PHP. Without a message they do nothing. All methods return the notifier
// for chaining. A Notifier is safe for concurrent use.
type Notifier struct {
	mu       sync.Mutex
	store    Store
	messages []Message
}

// New returns a notifier over store.
func New(store Store) *Notifier {
	return &Notifier{store: store, messages: store.Queued()}
}

// Message flashes an info message, flash('Message'). An empty message is
// ignored.
func (n *Notifier) Message(text string) *Notifier { return n.Add(NewMessage(text)) }

// Info flashes an info message, flash()->info().
func (n *Notifier) Info(text string) *Notifier {
	return n.Add(NewMessage(text).WithLevel(LevelInfo))
}

// Success flashes a success message, flash()->success().
func (n *Notifier) Success(text string) *Notifier {
	return n.Add(NewMessage(text).WithLevel(LevelSuccess))
}

// Warning flashes a warning message, flash()->warning().
func (n *Notifier) Warning(text string) *Notifier {
	return n.Add(NewMessage(text).WithLevel(LevelWarning))
}

// Error flashes a danger message, flash()->error().
func (n *Notifier) Error(text string) *Notifier {
	return n.Add(NewMessage(text).WithLevel(LevelDanger))
}

// Overlay flashes an overlay modal with a title,
// flash()->overlay('Modal Message', 'Modal Title'). An empty title becomes
// [DefaultOverlayTitle].
func (n *Notifier) Overlay(text, title string) *Notifier {
	return n.Add(NewOverlay(text, title))
}

// Add flashes a message you built yourself. An empty message is ignored.
func (n *Notifier) Add(message Message) *Notifier {
	if message.Message == "" {
		return n
	}
	if message.Level == "" {
		message.Level = LevelInfo
	}

	n.mu.Lock()
	defer n.mu.Unlock()

	n.messages = append(n.messages, message)
	n.store.Flash(n.messages)

	return n
}

// Level sets the level of the last message.
func (n *Notifier) Level(level Level) *Notifier {
	return n.updateLast(func(m *Message) { *m = m.WithLevel(level) })
}

// Title sets the title of the last message.
func (n *Notifier) Title(title string) *Notifier {
	return n.updateLast(func(m *Message) { *m = m.WithTitle(title) })
}

// Important adds a close button to the last message,
// flash('Message')->important().
func (n *Notifier) Important() *Notifier {
	return n.updateLast(func(m *Message) { *m = m.AsImportant() })
}

// AsOverlay turns the last message into an overlay with a title,
// flash('Message')->overlay().
func (n *Notifier) AsOverlay(title string) *Notifier {
	return n.updateLast(func(m *Message) { *m = m.AsOverlay(title) })
}

// AsHTML marks the last message as trusted HTML. Never use it for user input.
func (n *Notifier) AsHTML() *Notifier {
	return n.updateLast(func(m *Message) { *m = m.AsHTML() })
}

// Clear removes every notification: the ones flashed in this request and the
// ones the previous request left for this page. In PHP, clear() only emptied
// the notifier's own list.
func (n *Notifier) Clear() *Notifier {
	n.mu.Lock()
	defer n.mu.Unlock()

	n.messages = nil
	n.store.Forget()

	return n
}

// Messages returns a copy of the messages flashed during this request.
func (n *Notifier) Messages() []Message {
	n.mu.Lock()
	defer n.mu.Unlock()

	return append([]Message(nil), n.messages...)
}

// Pending returns the messages a view shows now, see [Store.Pending].
func (n *Notifier) Pending() []Message { return n.store.Pending() }

// Store returns the store the notifier writes to.
func (n *Notifier) Store() Store { return n.store }

func (n *Notifier) updateLast(update func(*Message)) *Notifier {
	n.mu.Lock()
	defer n.mu.Unlock()

	if len(n.messages) == 0 {
		return n
	}
	update(&n.messages[len(n.messages)-1])
	n.store.Flash(n.messages)

	return n
}
