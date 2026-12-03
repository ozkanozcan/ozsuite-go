package logfake

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"reflect"
	"time"
)

// Channel captures the lines written to one named log channel or stack. Get
// one from [Fake.Channel], [Fake.Stack] or [Fake.Build]. The assertion methods
// report a failure on the test the [Fake] was created with and return the
// channel, so they chain.
type Channel struct {
	f     *Fake
	name  string
	stack bool

	// Everything below is guarded by f.mu.
	logs      []Entry
	context   Context
	forgotten int
	isForgot  bool
}

func newChannel(f *Fake, name string, stack bool) *Channel {
	return &Channel{f: f, name: name, stack: stack, context: Context{}}
}

// Name returns the channel's name. A stack is named "stack::<name>:<channels>".
func (c *Channel) Name() string { return c.name }

// Handler returns a slog.Handler that records into this channel.
func (c *Channel) Handler() slog.Handler { return &handler{f: c.f, ch: c} }

// Logger returns a logger that records into this channel.
func (c *Channel) Logger() *slog.Logger { return slog.New(c.Handler()) }

// appendLocked records one line. The caller holds f.mu.
func (c *Channel) appendLocked(level slog.Level, msg string, data Context, when time.Time) {
	c.logs = append(c.logs, Entry{
		Level:                 LevelName(level),
		SlogLevel:             level,
		Message:               msg,
		Context:               merge(c.context, data),
		TimesChannelForgotten: c.forgotten,
		Channel:               c.name,
		Time:                  when,
	})
}

// Log records a line at level. The arguments are alternating keys and values
// or slog.Attr, as for slog.Logger.Log.
func (c *Channel) Log(level slog.Level, msg string, args ...any) {
	c.Logger().Log(context.Background(), level, msg, args...)
}

// Emergency records a line at [LevelEmergency].
func (c *Channel) Emergency(msg string, args ...any) { c.Log(LevelEmergency, msg, args...) }

// Alert records a line at [LevelAlert].
func (c *Channel) Alert(msg string, args ...any) { c.Log(LevelAlert, msg, args...) }

// Critical records a line at [LevelCritical].
func (c *Channel) Critical(msg string, args ...any) { c.Log(LevelCritical, msg, args...) }

// Error records a line at [LevelError].
func (c *Channel) Error(msg string, args ...any) { c.Log(LevelError, msg, args...) }

// Warning records a line at [LevelWarning].
func (c *Channel) Warning(msg string, args ...any) { c.Log(LevelWarning, msg, args...) }

// Notice records a line at [LevelNotice].
func (c *Channel) Notice(msg string, args ...any) { c.Log(LevelNotice, msg, args...) }

// Info records a line at [LevelInfo].
func (c *Channel) Info(msg string, args ...any) { c.Log(LevelInfo, msg, args...) }

// Debug records a line at [LevelDebug].
func (c *Channel) Debug(msg string, args ...any) { c.Log(LevelDebug, msg, args...) }

// WithContext adds context that the lines written afterwards carry, laid over
// the context the channel already has.
func (c *Channel) WithContext(ctx Context) *Channel {
	c.f.mu.Lock()
	defer c.f.mu.Unlock()
	c.context = merge(c.context, ctx)

	return c
}

// WithoutContext drops the context the channel carries.
func (c *Channel) WithoutContext() *Channel {
	c.f.mu.Lock()
	defer c.f.mu.Unlock()
	c.context = Context{}

	return c
}

// CurrentContext returns a copy of the context the channel carries now.
func (c *Channel) CurrentContext() Context {
	c.f.mu.Lock()
	defer c.f.mu.Unlock()

	return cloneContext(c.context)
}

// Logs returns a copy of every line the channel captured, oldest first.
func (c *Channel) Logs() []Entry {
	c.f.mu.Lock()
	defer c.f.mu.Unlock()

	return append([]Entry(nil), c.logs...)
}

// Logged returns the captured lines for which match is true.
func (c *Channel) Logged(match func(Entry) bool) []Entry {
	var out []Entry
	for _, e := range c.Logs() {
		if match(e) {
			out = append(out, e)
		}
	}

	return out
}

// IsCurrentlyForgotten reports whether the channel was forgotten and has not
// been resolved since.
func (c *Channel) IsCurrentlyForgotten() bool {
	c.f.mu.Lock()
	defer c.f.mu.Unlock()

	return c.isForgot
}

// TimesForgotten returns how many times the channel was forgotten.
func (c *Channel) TimesForgotten() int {
	c.f.mu.Lock()
	defer c.f.mu.Unlock()

	return c.forgotten
}

// Dump prints the captured lines for which match is true, as indented JSON,
// to the fake's output ([Fake.SetOutput], standard output by default). A nil
// match prints all of them. Go has no dd, so stop the test yourself after it.
func (c *Channel) Dump(match func(Entry) bool) *Channel {
	c.f.dump(c.Logs(), match)

	return c
}

// AssertLogged fails the test unless at least one captured line satisfies
// match. An optional message replaces the default failure text.
func (c *Channel) AssertLogged(match func(Entry) bool, message ...string) *Channel {
	c.f.t.Helper()
	if len(c.Logged(match)) == 0 {
		c.f.t.Errorf("%s", pick(message, fmt.Sprintf("Expected log was not created in the [%s] channel.", c.name)))
	}

	return c
}

// AssertLoggedTimes fails the test unless exactly times captured lines
// satisfy match.
func (c *Channel) AssertLoggedTimes(match func(Entry) bool, times int, message ...string) *Channel {
	c.f.t.Helper()
	if n := len(c.Logged(match)); n != times {
		c.f.t.Errorf("%s", pick(message, fmt.Sprintf("Expected log was not created [%d] times in the [%s] channel. Instead was created [%d] times.", times, c.name, n)))
	}

	return c
}

// AssertNotLogged fails the test if any captured line satisfies match.
func (c *Channel) AssertNotLogged(match func(Entry) bool, message ...string) *Channel {
	c.f.t.Helper()

	return c.AssertLoggedTimes(match, 0, message...)
}

// AssertNothingLogged fails the test if the channel captured any line.
func (c *Channel) AssertNothingLogged(message ...string) *Channel {
	c.f.t.Helper()
	if n := len(c.Logs()); n != 0 {
		c.f.t.Errorf("%s", pick(message, fmt.Sprintf("Expected [0] logs to be created in the [%s] channel. Found [%d] instead.", c.name, n)))
	}

	return c
}

// AssertWasForgotten fails the test unless the channel was forgotten at least
// once. It is not available on a stack, which cannot be forgotten.
func (c *Channel) AssertWasForgotten(message ...string) *Channel {
	c.f.t.Helper()
	if c.refuseStack("AssertWasForgotten") {
		return c
	}
	if c.TimesForgotten() == 0 {
		c.f.t.Errorf("%s", pick(message, fmt.Sprintf("Expected the [%s] channel to be forgotten at least once. It was forgotten [0] times.", c.name)))
	}

	return c
}

// AssertWasForgottenTimes fails the test unless the channel was forgotten
// exactly times times. It is not available on a stack.
func (c *Channel) AssertWasForgottenTimes(times int, message ...string) *Channel {
	c.f.t.Helper()
	if c.refuseStack("AssertWasForgottenTimes") {
		return c
	}
	if n := c.TimesForgotten(); n != times {
		c.f.t.Errorf("%s", pick(message, fmt.Sprintf("Expected the [%s] channel to be forgotten [%d] times. It was forgotten [%d] times.", c.name, times, n)))
	}

	return c
}

// AssertWasNotForgotten fails the test if the channel was ever forgotten. It
// is not available on a stack.
func (c *Channel) AssertWasNotForgotten(message ...string) *Channel {
	c.f.t.Helper()
	if c.refuseStack("AssertWasNotForgotten") {
		return c
	}

	return c.AssertWasForgottenTimes(0, message...)
}

// AssertCurrentContext fails the test unless the context the channel carries
// now equals expected. It is not available on a stack, whose context is reset
// each time the fake resolves it.
func (c *Channel) AssertCurrentContext(expected Context, message ...string) *Channel {
	c.f.t.Helper()
	if c.refuseStack("AssertCurrentContext") {
		return c
	}
	current := c.CurrentContext()
	if !sameContext(expected, current) {
		c.f.t.Errorf("%s", pick(message, fmt.Sprintf("Expected to find the context [%s] in the [%s] channel. Found [%s] instead.", asJSON(expected), c.name, asJSON(current))))
	}

	return c
}

// AssertCurrentContextFunc fails the test unless match returns true for the
// context the channel carries now. It is not available on a stack.
func (c *Channel) AssertCurrentContextFunc(match func(Context) bool, message ...string) *Channel {
	c.f.t.Helper()
	if c.refuseStack("AssertCurrentContextFunc") {
		return c
	}
	current := c.CurrentContext()
	if !match(current) {
		c.f.t.Errorf("%s", pick(message, fmt.Sprintf("Unexpected context found in the [%s] channel. Found [%s].", c.name, asJSON(current))))
	}

	return c
}

// refuseStack reports a misuse failure and returns true when c is a stack.
func (c *Channel) refuseStack(method string) bool {
	if !c.stack {
		return false
	}
	c.f.t.Helper()
	c.f.t.Errorf("Cannot call Stack(...).%s(...) as stack contexts are reset each time they are resolved and a stack cannot be forgotten.", method)

	return true
}

func pick(message []string, fallback string) string {
	if len(message) > 0 && message[0] != "" {
		return message[0]
	}

	return fallback
}

func asJSON(v any) string {
	if v == nil {
		return "{}"
	}
	b, err := json.Marshal(v)
	if err != nil {
		return fmt.Sprintf("%v", v)
	}

	return string(b)
}

// sameContext compares two contexts, treating nil and empty as equal and
// numbers by their JSON form, so int 1 and float64 1 match.
func sameContext(a, b Context) bool {
	if len(a) == 0 && len(b) == 0 {
		return true
	}
	if reflect.DeepEqual(a, b) {
		return true
	}
	ja, errA := json.Marshal(a)
	jb, errB := json.Marshal(b)

	return errA == nil && errB == nil && string(ja) == string(jb)
}
