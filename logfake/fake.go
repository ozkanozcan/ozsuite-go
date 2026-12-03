// Package logfake is a fake logger for tests: it captures what the code under
// test writes to each log channel or stack and gives assertions over it.
//
// It is the Go counterpart of timacdonald/log-fake. Create a [Fake] with
// [New], hand its Logger (or Handler) to the code under test, and assert:
//
//	fake := logfake.New(t)
//	logger := fake.Logger()
//
//	logger.Info("User logged in.", "id", 7)
//
//	fake.AssertLogged(func(e logfake.Entry) bool {
//		return e.Level == "info" && e.Context["id"] == int64(7)
//	})
//
// Each channel keeps its own lines: fake.Channel("slack").AssertNothingLogged().
// Stacks, on-demand channels, forgetting a channel and context shared across
// channels behave as in the PHP package. Assertion failures go to the test
// with t.Errorf, so the test goes on and a chain of assertions reports every
// failure.
//
// The package uses only the standard library. A fake is safe for concurrent
// use. It is a community package, not an official Laravel package.
package logfake

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"os"
	"slices"
	"strings"
	"sync"
)

// TB is the part of testing.TB the fake needs. *testing.T, *testing.B and
// testing.TB satisfy it.
type TB interface {
	Helper()
	Errorf(format string, args ...any)
}

// DefaultChannelName is the channel lines go to until [Fake.SetDefaultChannel]
// says otherwise, like Laravel's "null" fallback.
const DefaultChannelName = "null"

// Fake captures log lines per channel and per stack.
type Fake struct {
	t TB

	mu          sync.Mutex
	channels    map[string]*Channel
	chOrder     []*Channel
	stacks      map[string]*Channel
	stOrder     []*Channel
	shared      Context
	defaultName string
	out         io.Writer
	attrs       func(context.Context) []slog.Attr
}

// New returns a fake that reports assertion failures on t.
func New(t TB) *Fake {
	return &Fake{
		t:           t,
		channels:    map[string]*Channel{},
		stacks:      map[string]*Channel{},
		shared:      Context{},
		defaultName: DefaultChannelName,
		out:         os.Stdout,
	}
}

// SetDefaultChannel sets the channel that [Fake.Handler], [Fake.Logger] and the
// methods of Fake that mirror Channel use (Laravel's logging.default).
func (f *Fake) SetDefaultChannel(name string) *Fake {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.defaultName = name

	return f
}

// DefaultChannel returns the name of the default channel.
func (f *Fake) DefaultChannel() string {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.defaultName
}

// SetOutput sets where the Dump methods print. The default is standard output.
func (f *Fake) SetOutput(w io.Writer) *Fake {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.out = w

	return f
}

// SetContextAttrs sets a function that returns attributes to add to every
// line from the context of the log call, such as request ids. They have the
// lowest priority: attributes of the line itself win. The Laravel Go adapter
// does not need it, the framework's handler already adds them.
func (f *Fake) SetContextAttrs(fn func(context.Context) []slog.Attr) *Fake {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.attrs = fn

	return f
}

// Handler returns a slog.Handler that records into the default channel. The
// channel is resolved on every record, so it is remembered again after it was
// forgotten and picks up the shared context, as with Laravel's Log facade.
func (f *Fake) Handler() slog.Handler { return &handler{f: f} }

// Logger returns a logger over [Fake.Handler].
func (f *Fake) Logger() *slog.Logger { return slog.New(f.Handler()) }

// SetDefault makes the fake's logger the process-wide slog default, the way
// LogFake::bind() swaps the Log facade. It returns a function that puts the
// previous default back; call it from t.Cleanup.
func (f *Fake) SetDefault() (restore func()) {
	prev := slog.Default()
	slog.SetDefault(f.Logger())

	return func() { slog.SetDefault(prev) }
}

// resolveLocked returns the named channel, creating it, marks it remembered
// and lays the shared context over its own. The caller holds f.mu.
func (f *Fake) resolveLocked(name string) *Channel {
	ch, ok := f.channels[name]
	if !ok {
		ch = newChannel(f, name, false)
		f.channels[name] = ch
		f.chOrder = append(f.chOrder, ch)
	}
	ch.isForgot = false
	ch.context = merge(ch.context, f.shared)

	return ch
}

// Channel returns the named channel, creating it on first use. An empty name
// means the default channel. Resolving a channel makes it remembered again and
// adds the shared context to it. It is Laravel's Log::channel() and
// Log::driver().
func (f *Fake) Channel(name string) *Channel {
	f.mu.Lock()
	defer f.mu.Unlock()
	if name == "" {
		name = f.defaultName
	}

	return f.resolveLocked(name)
}

// Driver is an alias of [Fake.Channel].
func (f *Fake) Driver(name string) *Channel { return f.Channel(name) }

// Build returns an on-demand channel for config, like Log::build(). Equal
// configurations give the same channel, and its context starts empty. The
// shared context is added to it.
func (f *Fake) Build(config map[string]any) *Channel {
	name := "ondemand::" + asJSON(config)
	if config == nil {
		name = "ondemand::{}"
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	ch := f.resolveLocked(name)
	ch.context = Context{}

	return ch
}

// Stack returns the stack of channels, like Log::stack(). The same channels
// (in any order) and name give the same stack, and its context is reset each
// time it is returned. An empty name is "unnamed". Shared context is not added
// to a stack.
func (f *Fake) Stack(channels []string, name string) *Channel {
	if name == "" {
		name = "unnamed"
	}
	sorted := slices.Clone(channels)
	slices.Sort(sorted)
	key := "stack::" + name + ":" + strings.Join(sorted, ",")

	f.mu.Lock()
	defer f.mu.Unlock()
	ch, ok := f.stacks[key]
	if !ok {
		ch = newChannel(f, key, true)
		f.stacks[key] = ch
		f.stOrder = append(f.stOrder, ch)
	}
	ch.context = Context{}

	return ch
}

// ForgetChannel forgets the named channel (the default when name is empty):
// it counts one more time forgotten, is marked forgotten and loses its
// context. Resolving it again with [Fake.Channel] remembers it.
func (f *Fake) ForgetChannel(name string) *Fake {
	f.mu.Lock()
	defer f.mu.Unlock()
	if name == "" {
		name = f.defaultName
	}
	ch := f.resolveLocked(name)
	ch.forgotten++
	ch.isForgot = true
	ch.context = Context{}

	return f
}

// Channels returns the channels that were resolved, by name. Stacks are not
// included.
func (f *Fake) Channels() map[string]*Channel {
	f.mu.Lock()
	defer f.mu.Unlock()

	return maps.Clone(f.channels)
}

// ShareContext adds context to every channel resolved so far and to every
// channel resolved from now on, like Log::shareContext().
func (f *Fake) ShareContext(ctx Context) *Fake {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, ch := range f.chOrder {
		ch.context = merge(ch.context, ctx)
	}
	f.shared = merge(f.shared, ctx)

	return f
}

// SharedContext returns a copy of the shared context.
func (f *Fake) SharedContext() Context {
	f.mu.Lock()
	defer f.mu.Unlock()

	return cloneContext(f.shared)
}

// AllLogs returns every line of every channel, then of every stack, each in
// the order the channel or stack was created.
func (f *Fake) AllLogs() []Entry {
	f.mu.Lock()
	all := slices.Concat(f.chOrder, f.stOrder)
	f.mu.Unlock()

	var out []Entry
	for _, ch := range all {
		out = append(out, ch.Logs()...)
	}

	return out
}

// DumpAll prints every line, from all channels and stacks, for which match is
// true (all when match is nil), as indented JSON.
func (f *Fake) DumpAll(match func(Entry) bool) *Fake {
	f.dump(f.AllLogs(), match)

	return f
}

func (f *Fake) dump(entries []Entry, match func(Entry) bool) {
	rows := make([]map[string]any, 0, len(entries))
	for _, e := range entries {
		if match == nil || match(e) {
			rows = append(rows, e.ToMap())
		}
	}
	b, err := json.MarshalIndent(rows, "", "  ")
	f.mu.Lock()
	out := f.out
	f.mu.Unlock()
	if err != nil {
		_, _ = fmt.Fprintf(out, "%v\n", rows)

		return
	}
	_, _ = fmt.Fprintf(out, "%s\n", b)
}

// AssertChannelIsCurrentlyForgotten fails the test unless the named channel
// exists and is forgotten (not resolved since it was forgotten).
func (f *Fake) AssertChannelIsCurrentlyForgotten(name string, message ...string) *Fake {
	f.t.Helper()
	f.mu.Lock()
	ch, ok := f.channels[name]
	forgotten := ok && ch.isForgot
	f.mu.Unlock()
	if !forgotten {
		f.t.Errorf("%s", pick(message, fmt.Sprintf("Expected to find the [%s] channel to be forgotten. It was not.", name)))
	}

	return f
}

// AssertHasSharedContext fails the test unless the shared context equals
// expected.
func (f *Fake) AssertHasSharedContext(expected Context, message ...string) *Fake {
	f.t.Helper()
	if !sameContext(expected, f.SharedContext()) {
		f.t.Errorf("%s", pick(message, "Expected shared context was not found."))
	}

	return f
}

// AssertHasSharedContextFunc fails the test unless match returns true for the
// shared context.
func (f *Fake) AssertHasSharedContextFunc(match func(Context) bool, message ...string) *Fake {
	f.t.Helper()
	if !match(f.SharedContext()) {
		f.t.Errorf("%s", pick(message, "Expected shared context was not found."))
	}

	return f
}

// The methods below act on the default channel, like the PHP LogFake's
// @mixin of ChannelFake.

// Log records a line on the default channel.
func (f *Fake) Log(level slog.Level, msg string, args ...any) {
	f.Channel("").Log(level, msg, args...)
}

// Emergency records a line at [LevelEmergency] on the default channel.
func (f *Fake) Emergency(msg string, args ...any) { f.Log(LevelEmergency, msg, args...) }

// Alert records a line at [LevelAlert] on the default channel.
func (f *Fake) Alert(msg string, args ...any) { f.Log(LevelAlert, msg, args...) }

// Critical records a line at [LevelCritical] on the default channel.
func (f *Fake) Critical(msg string, args ...any) { f.Log(LevelCritical, msg, args...) }

// Error records a line at [LevelError] on the default channel.
func (f *Fake) Error(msg string, args ...any) { f.Log(LevelError, msg, args...) }

// Warning records a line at [LevelWarning] on the default channel.
func (f *Fake) Warning(msg string, args ...any) { f.Log(LevelWarning, msg, args...) }

// Notice records a line at [LevelNotice] on the default channel.
func (f *Fake) Notice(msg string, args ...any) { f.Log(LevelNotice, msg, args...) }

// Info records a line at [LevelInfo] on the default channel.
func (f *Fake) Info(msg string, args ...any) { f.Log(LevelInfo, msg, args...) }

// Debug records a line at [LevelDebug] on the default channel.
func (f *Fake) Debug(msg string, args ...any) { f.Log(LevelDebug, msg, args...) }

// Logs returns the lines of the default channel.
func (f *Fake) Logs() []Entry { return f.Channel("").Logs() }

// WithContext adds context to the default channel.
func (f *Fake) WithContext(ctx Context) *Channel { return f.Channel("").WithContext(ctx) }

// WithoutContext drops the default channel's context.
func (f *Fake) WithoutContext() *Channel { return f.Channel("").WithoutContext() }

// Dump prints the default channel's lines for which match is true.
func (f *Fake) Dump(match func(Entry) bool) *Fake {
	f.Channel("").Dump(match)

	return f
}

// AssertLogged asserts on the default channel, see [Channel.AssertLogged].
func (f *Fake) AssertLogged(match func(Entry) bool, message ...string) *Fake {
	f.t.Helper()
	f.Channel("").AssertLogged(match, message...)

	return f
}

// AssertLoggedTimes asserts on the default channel, see [Channel.AssertLoggedTimes].
func (f *Fake) AssertLoggedTimes(match func(Entry) bool, times int, message ...string) *Fake {
	f.t.Helper()
	f.Channel("").AssertLoggedTimes(match, times, message...)

	return f
}

// AssertNotLogged asserts on the default channel, see [Channel.AssertNotLogged].
func (f *Fake) AssertNotLogged(match func(Entry) bool, message ...string) *Fake {
	f.t.Helper()
	f.Channel("").AssertNotLogged(match, message...)

	return f
}

// AssertNothingLogged asserts on the default channel, see [Channel.AssertNothingLogged].
func (f *Fake) AssertNothingLogged(message ...string) *Fake {
	f.t.Helper()
	f.Channel("").AssertNothingLogged(message...)

	return f
}

// AssertWasForgotten asserts on the default channel, see [Channel.AssertWasForgotten].
// Like the PHP mixin it resolves the channel first, which remembers it.
func (f *Fake) AssertWasForgotten(message ...string) *Fake {
	f.t.Helper()
	f.Channel("").AssertWasForgotten(message...)

	return f
}

// AssertWasForgottenTimes asserts on the default channel, see [Channel.AssertWasForgottenTimes].
func (f *Fake) AssertWasForgottenTimes(times int, message ...string) *Fake {
	f.t.Helper()
	f.Channel("").AssertWasForgottenTimes(times, message...)

	return f
}

// AssertWasNotForgotten asserts on the default channel, see [Channel.AssertWasNotForgotten].
func (f *Fake) AssertWasNotForgotten(message ...string) *Fake {
	f.t.Helper()
	f.Channel("").AssertWasNotForgotten(message...)

	return f
}

// AssertCurrentContext asserts on the default channel, see [Channel.AssertCurrentContext].
func (f *Fake) AssertCurrentContext(expected Context, message ...string) *Fake {
	f.t.Helper()
	f.Channel("").AssertCurrentContext(expected, message...)

	return f
}

// AssertCurrentContextFunc asserts on the default channel, see [Channel.AssertCurrentContextFunc].
func (f *Fake) AssertCurrentContextFunc(match func(Context) bool, message ...string) *Fake {
	f.t.Helper()
	f.Channel("").AssertCurrentContextFunc(match, message...)

	return f
}
