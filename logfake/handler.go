package logfake

import (
	"context"
	"log/slog"
	"maps"
	"time"
)

// handler is the slog.Handler of a channel, or of the fake's default channel
// when ch is nil. WithAttrs and WithGroup return derived handlers that write
// to the same channel, so logger.With(...) works as it does with any handler.
type handler struct {
	f      *Fake
	ch     *Channel // nil: resolve the default channel on every record
	groups []string
	bound  Context // attributes of WithAttrs, already nested under their groups
}

// Enabled reports true for every level: a fake captures everything.
func (h *handler) Enabled(context.Context, slog.Level) bool { return true }

// Handle records the line.
func (h *handler) Handle(ctx context.Context, r slog.Record) error {
	data := Context{}
	if h.f.attrs != nil {
		for _, a := range h.f.attrs(ctx) {
			put(data, nil, a)
		}
	}
	deepMerge(data, h.bound)
	r.Attrs(func(a slog.Attr) bool {
		put(data, h.groups, a)

		return true
	})
	when := r.Time
	if when.IsZero() {
		when = time.Now()
	}

	f := h.f
	f.mu.Lock()
	defer f.mu.Unlock()
	ch := h.ch
	if ch == nil {
		ch = f.resolveLocked(f.defaultName)
	}
	ch.appendLocked(r.Level, r.Message, data, when)

	return nil
}

// WithAttrs returns a handler that adds attrs to every line.
func (h *handler) WithAttrs(attrs []slog.Attr) slog.Handler {
	if len(attrs) == 0 {
		return h
	}
	next := *h
	next.bound = cloneContext(h.bound)
	for _, a := range attrs {
		put(next.bound, h.groups, a)
	}

	return &next
}

// WithGroup returns a handler that puts the attributes added afterwards under
// name.
func (h *handler) WithGroup(name string) slog.Handler {
	if name == "" {
		return h
	}
	next := *h
	next.groups = append(append([]string(nil), h.groups...), name)

	return &next
}

// put stores attr in data under the group path. Empty groups are dropped, a
// group with an empty key is inlined, as slog specifies.
func put(data Context, groups []string, a slog.Attr) {
	a.Value = a.Value.Resolve()
	if a.Equal(slog.Attr{}) {
		return
	}
	target := data
	for _, g := range groups {
		child, ok := target[g].(Context)
		if !ok {
			child = Context{}
			target[g] = child
		}
		target = child
	}
	if a.Value.Kind() == slog.KindGroup {
		members := a.Value.Group()
		if len(members) == 0 {
			return
		}
		if a.Key == "" {
			for _, m := range members {
				put(data, groups, m)
			}

			return
		}
		child, ok := target[a.Key].(Context)
		if !ok {
			child = Context{}
			target[a.Key] = child
		}
		for _, m := range members {
			put(child, nil, m)
		}

		return
	}
	target[a.Key] = a.Value.Any()
}

// deepMerge copies src into dst, merging nested contexts.
func deepMerge(dst, src Context) {
	for k, v := range src {
		if sub, ok := v.(Context); ok {
			if existing, ok := dst[k].(Context); ok {
				deepMerge(existing, sub)

				continue
			}
			dst[k] = cloneContext(sub)

			continue
		}
		dst[k] = v
	}
}

func cloneContext(c Context) Context {
	out := make(Context, len(c))
	for k, v := range c {
		if sub, ok := v.(Context); ok {
			out[k] = cloneContext(sub)

			continue
		}
		out[k] = v
	}

	return out
}

// merge returns a new context with b laid over a, like PHP's array_merge.
func merge(a, b Context) Context {
	out := make(Context, len(a)+len(b))
	maps.Copy(out, a)
	maps.Copy(out, b)

	return out
}
