package flash

import "sync"

// Store keeps flashed messages until the next request, the counterpart of
// Laracasts\Flash\SessionStore. It holds one list that lives for the current
// and the next request, like flash data in a session.
type Store interface {
	// Flash replaces the list flashed for the next request.
	Flash(messages []Message)
	// Queued returns the messages flashed during the current request, which
	// the next request will see.
	Queued() []Message
	// Pending returns the messages a view shows now: those the previous
	// request flashed, or those this request flashed.
	Pending() []Message
	// Forget removes every message, queued or pending.
	Forget()
}

// MemoryStore is a [Store] that keeps the messages in memory. It stands in for
// a session in tests and in programs without one. It is safe for concurrent
// use.
type MemoryStore struct {
	mu       sync.Mutex
	messages []Message
	queued   bool
}

// NewMemoryStore returns an empty store.
func NewMemoryStore() *MemoryStore { return &MemoryStore{} }

// NextRequest ends the current request: messages flashed during it stay for
// the next one, older messages are dropped, as a session ages its flash data.
func (s *MemoryStore) NextRequest() {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.queued {
		s.queued = false

		return
	}
	s.messages = nil
}

// Flash implements [Store].
func (s *MemoryStore) Flash(messages []Message) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.messages = append([]Message(nil), messages...)
	s.queued = true
}

// Queued implements [Store].
func (s *MemoryStore) Queued() []Message {
	s.mu.Lock()
	defer s.mu.Unlock()

	if !s.queued {
		return nil
	}

	return append([]Message(nil), s.messages...)
}

// Pending implements [Store].
func (s *MemoryStore) Pending() []Message {
	s.mu.Lock()
	defer s.mu.Unlock()

	return append([]Message(nil), s.messages...)
}

// Forget implements [Store].
func (s *MemoryStore) Forget() {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.messages = nil
	s.queued = false
}
