package redirects

import (
	"context"
	"sort"
	"sync"
	"time"
)

// Miss describes a request that answered 404 and that no rule handled.
type Miss struct {
	// Path is the request path.
	Path string
	// Method is the request method. Empty means GET.
	Method string
	// Referer, UserAgent and IP are stored with the missing URL when not empty.
	Referer, UserAgent, IP string
	// Status is the response status that triggered the lookup. Zero means 404.
	Status int
}

// Recorder keeps track of the URLs that are missing. The Redirector calls
// Record for every 404 without a rule; errors are logged and never change the
// response.
type Recorder interface {
	// Record stores one miss.
	Record(ctx context.Context, miss Miss) error
}

// MissingURL is a path that answered 404, with how often.
type MissingURL struct {
	// Path is the normalized request path.
	Path string
	// HitCount is how many times the path was requested.
	HitCount int64
	// Referer, UserAgent and IP are those of the latest request that had them.
	Referer, UserAgent, IP string
	// FirstSeen and LastSeen are the times of the first and the latest request.
	FirstSeen, LastSeen time.Time
}

// MemoryRecorder is a Recorder that keeps missing URLs in memory. It is safe
// for concurrent use. Create it with NewMemoryRecorder.
type MemoryRecorder struct {
	mu    sync.Mutex
	max   int
	items map[string]*MissingURL
	now   func() time.Time
}

// NewMemoryRecorder returns a recorder that holds at most max paths. At the
// limit new paths are not recorded but known ones are still counted, so a bot
// requesting random URLs cannot grow it without bound. Zero or negative means
// no limit.
func NewMemoryRecorder(max int) *MemoryRecorder {
	return &MemoryRecorder{max: max, items: map[string]*MissingURL{}, now: time.Now}
}

// Record implements Recorder. A path longer than MaxLength characters is not
// stored, because cutting it would merge different paths.
func (m *MemoryRecorder) Record(_ context.Context, miss Miss) error {
	path := NormalizePath(miss.Path)
	if len([]rune(path)) > MaxLength {
		return nil
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	now := m.now()
	item, ok := m.items[path]
	if !ok {
		if m.max > 0 && len(m.items) >= m.max {
			return nil
		}
		item = &MissingURL{Path: path, FirstSeen: now}
		m.items[path] = item
	}
	item.HitCount++
	item.LastSeen = now
	if miss.Referer != "" {
		item.Referer = truncate(miss.Referer, MaxLength)
	}
	if miss.UserAgent != "" {
		item.UserAgent = truncate(miss.UserAgent, MaxLength)
	}
	if miss.IP != "" {
		item.IP = miss.IP
	}

	return nil
}

// List returns a copy of the recorded URLs, the most requested first.
func (m *MemoryRecorder) List() []MissingURL {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]MissingURL, 0, len(m.items))
	for _, item := range m.items {
		out = append(out, *item)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].HitCount != out[j].HitCount {
			return out[i].HitCount > out[j].HitCount
		}

		return out[i].Path < out[j].Path
	})

	return out
}

// Prune removes the URLs not seen since before and returns how many it removed.
func (m *MemoryRecorder) Prune(before time.Time) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	n := 0
	for path, item := range m.items {
		if item.LastSeen.Before(before) {
			delete(m.items, path)
			n++
		}
	}

	return n
}
