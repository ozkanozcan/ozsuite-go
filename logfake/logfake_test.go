package logfake_test

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"testing"

	"github.com/ozkanozcan/ozsuite-go/logfake"
)

// recorder is a TB that collects failures instead of failing the test.
type recorder struct{ failures []string }

func (r *recorder) Helper() {}
func (r *recorder) Errorf(format string, args ...any) {
	r.failures = append(r.failures, fmt.Sprintf(format, args...))
}

func (r *recorder) only(t *testing.T) string {
	t.Helper()
	if len(r.failures) != 1 {
		t.Fatalf("failures = %q, want exactly one", r.failures)
	}

	return r.failures[0]
}

func msg(text string) func(logfake.Entry) bool {
	return func(e logfake.Entry) bool { return e.Message == text }
}

func TestLevelNames(t *testing.T) {
	cases := map[slog.Level]string{
		slog.LevelDebug - 4:        "debug",
		slog.LevelDebug:            "debug",
		slog.LevelInfo:             "info",
		logfake.LevelNotice:        "notice",
		slog.LevelWarn:             "warning",
		slog.LevelError:            "error",
		logfake.LevelCritical:      "critical",
		logfake.LevelAlert:         "alert",
		logfake.LevelEmergency:     "emergency",
		logfake.LevelEmergency + 3: "emergency",
		slog.LevelInfo + 1:         "info",
	}
	for level, want := range cases {
		if got := logfake.LevelName(level); got != want {
			t.Errorf("LevelName(%d) = %q, want %q", level, got, want)
		}
	}
}

func TestCapturesLevelsMessageAndContext(t *testing.T) {
	fake := logfake.New(t)
	fake.Logger().Info("hello", "id", 7, slog.Group("user", "name", "ann", "age", 3))
	ch := fake.Channel("")
	ch.Emergency("e")
	ch.Alert("a")
	ch.Critical("c")
	ch.Error("err")
	ch.Warning("w")
	ch.Notice("n")
	ch.Info("i")
	ch.Debug("d")

	logs := fake.Logs()
	if len(logs) != 9 {
		t.Fatalf("got %d logs, want 9", len(logs))
	}
	first := logs[0]
	if first.Level != "info" || first.Message != "hello" || first.Channel != "null" {
		t.Errorf("first = %+v", first)
	}
	if first.Context["id"] != int64(7) {
		t.Errorf("id = %#v", first.Context["id"])
	}
	user, ok := first.Context["user"].(logfake.Context)
	if !ok || user["name"] != "ann" || user["age"] != int64(3) {
		t.Errorf("user = %#v", first.Context["user"])
	}
	var names []string
	for _, e := range logs[1:] {
		names = append(names, e.Level)
	}
	if got := strings.Join(names, ","); got != "emergency,alert,critical,error,warning,notice,info,debug" {
		t.Errorf("levels = %s", got)
	}
	if first.Time.IsZero() {
		t.Error("time not set")
	}
	m := first.ToMap()
	if m["message"] != "hello" || m["channel"] != "null" || m["times_channel_has_been_forgotten_at_time_of_writing_log"] != 0 {
		t.Errorf("ToMap = %#v", m)
	}
}

func TestSlogDerivedHandlers(t *testing.T) {
	fake := logfake.New(t)
	logger := fake.Logger().With("a", 1).WithGroup("g").With("b", 2)
	logger.Info("x", "c", 3)
	logger.WithGroup("").Info("y")

	logs := fake.Logs()
	g, ok := logs[0].Context["g"].(logfake.Context)
	if !ok || logs[0].Context["a"] != int64(1) || g["b"] != int64(2) || g["c"] != int64(3) {
		t.Errorf("context = %#v", logs[0].Context)
	}
	if len(logs) != 2 || logs[1].Context["a"] != int64(1) {
		t.Errorf("second = %#v", logs)
	}
	// An empty group and the inlined empty-key group.
	fake.Logger().Info("z", slog.Group("empty"), slog.Group("", "inline", true))
	last := fake.Logs()[2]
	if _, has := last.Context["empty"]; has || last.Context["inline"] != true {
		t.Errorf("context = %#v", last.Context)
	}
}

func TestEnabledForEveryLevel(t *testing.T) {
	fake := logfake.New(t)
	if !fake.Handler().Enabled(context.Background(), slog.Level(-100)) {
		t.Error("not enabled")
	}
}

func TestContextAttrsHook(t *testing.T) {
	type key struct{}
	fake := logfake.New(t).SetContextAttrs(func(ctx context.Context) []slog.Attr {
		if v, ok := ctx.Value(key{}).(string); ok {
			return []slog.Attr{slog.String("request_id", v), slog.String("a", "from ctx")}
		}

		return nil
	})
	ctx := context.WithValue(context.Background(), key{}, "r-1")
	fake.Logger().InfoContext(ctx, "x", "a", "from line")

	got := fake.Logs()[0].Context
	if got["request_id"] != "r-1" || got["a"] != "from line" {
		t.Errorf("context = %#v", got)
	}
}

func TestAssertLogged(t *testing.T) {
	r := &recorder{}
	fake := logfake.New(r)
	fake.Logger().Info("one")

	fake.AssertLogged(msg("one"))
	if len(r.failures) != 0 {
		t.Fatalf("unexpected failures %q", r.failures)
	}
	fake.AssertLogged(msg("two"))
	if got := r.only(t); got != "Expected log was not created in the [null] channel." {
		t.Errorf("message = %q", got)
	}

	r.failures = nil
	fake.AssertLogged(msg("two"), "custom")
	if got := r.only(t); got != "custom" {
		t.Errorf("message = %q", got)
	}
}

func TestAssertLoggedTimesAndNotLogged(t *testing.T) {
	r := &recorder{}
	fake := logfake.New(r)
	fake.Logger().Info("one")
	fake.Logger().Info("one")

	fake.AssertLoggedTimes(msg("one"), 2).AssertNotLogged(msg("zero"))
	if len(r.failures) != 0 {
		t.Fatalf("unexpected failures %q", r.failures)
	}
	fake.AssertLoggedTimes(msg("one"), 3)
	if got := r.only(t); got != "Expected log was not created [3] times in the [null] channel. Instead was created [2] times." {
		t.Errorf("message = %q", got)
	}
	r.failures = nil
	fake.AssertNotLogged(msg("one"))
	if got := r.only(t); !strings.Contains(got, "Expected log was not created [0] times") {
		t.Errorf("message = %q", got)
	}
}

func TestAssertNothingLogged(t *testing.T) {
	r := &recorder{}
	fake := logfake.New(r)
	fake.AssertNothingLogged()
	if len(r.failures) != 0 {
		t.Fatalf("unexpected failures %q", r.failures)
	}
	fake.Logger().Info("x")
	fake.AssertNothingLogged()
	if got := r.only(t); got != "Expected [0] logs to be created in the [null] channel. Found [1] instead." {
		t.Errorf("message = %q", got)
	}
}

func TestChannelsKeepSeparateLogs(t *testing.T) {
	r := &recorder{}
	fake := logfake.New(r)
	fake.Channel("slack").Info("to slack")
	fake.Channel("daily").Warning("to daily")
	fake.Logger().Info("to default")

	fake.Channel("slack").AssertLogged(msg("to slack")).AssertNotLogged(msg("to daily"))
	fake.Channel("daily").AssertLoggedTimes(func(e logfake.Entry) bool { return e.Level == "warning" }, 1)
	fake.Channel("other").AssertNothingLogged()
	if len(r.failures) != 0 {
		t.Fatalf("unexpected failures %q", r.failures)
	}
	if len(fake.AllLogs()) != 3 {
		t.Errorf("AllLogs = %d", len(fake.AllLogs()))
	}
	if got := fake.Channel("slack").Logs()[0].Channel; got != "slack" {
		t.Errorf("channel = %q", got)
	}
	fake.Channel("slack").AssertLogged(msg("to daily"))
	if got := r.only(t); got != "Expected log was not created in the [slack] channel." {
		t.Errorf("message = %q", got)
	}
	if n := len(fake.Channels()); n != 4 {
		t.Errorf("Channels = %d, want 4 (null, slack, daily, other)", n)
	}
}

func TestDefaultChannelName(t *testing.T) {
	fake := logfake.New(t)
	if fake.DefaultChannel() != "null" {
		t.Errorf("default = %q", fake.DefaultChannel())
	}
	fake.SetDefaultChannel("stderr")
	fake.Logger().Info("x")
	if got := fake.Channel("stderr").Logs(); len(got) != 1 || got[0].Channel != "stderr" {
		t.Errorf("logs = %+v", got)
	}
	if fake.Driver("").Name() != "stderr" {
		t.Error("Driver default")
	}
}

func TestStacks(t *testing.T) {
	r := &recorder{}
	fake := logfake.New(r)
	a := fake.Stack([]string{"b", "a"}, "")
	b := fake.Stack([]string{"a", "b"}, "")
	if a != b || a.Name() != "stack::unnamed:a,b" {
		t.Errorf("stacks: %q %v", a.Name(), a == b)
	}
	if fake.Stack([]string{"a", "b"}, "named") == a {
		t.Error("named stack shared")
	}
	a.Info("in stack")
	fake.Stack([]string{"a", "b"}, "").AssertLogged(msg("in stack"))
	fake.Channel("a").AssertNothingLogged()
	if len(fake.AllLogs()) != 1 || fake.AllLogs()[0].Channel != "stack::unnamed:a,b" {
		t.Errorf("AllLogs = %+v", fake.AllLogs())
	}
	if len(fake.Channels()) != 1 {
		t.Errorf("Channels should not hold stacks: %d", len(fake.Channels()))
	}
	if len(r.failures) != 0 {
		t.Fatalf("unexpected failures %q", r.failures)
	}
}

func TestStackRefusesContextAndForgetAssertions(t *testing.T) {
	r := &recorder{}
	fake := logfake.New(r)
	s := fake.Stack([]string{"a"}, "")
	s.AssertCurrentContext(nil)
	s.AssertCurrentContextFunc(func(logfake.Context) bool { return true })
	s.AssertWasForgotten()
	s.AssertWasForgottenTimes(0)
	s.AssertWasNotForgotten()
	if len(r.failures) != 5 {
		t.Fatalf("failures = %q", r.failures)
	}
	for _, f := range r.failures {
		if !strings.HasPrefix(f, "Cannot call Stack(...).Assert") {
			t.Errorf("failure = %q", f)
		}
	}
}

func TestStackContextIsResetOnResolve(t *testing.T) {
	fake := logfake.New(t)
	fake.Stack([]string{"a"}, "").WithContext(logfake.Context{"k": "v"}).Info("one")
	fake.Stack([]string{"a"}, "").Info("two")
	logs := fake.AllLogs()
	if logs[0].Context["k"] != "v" || len(logs[1].Context) != 0 {
		t.Errorf("logs = %+v", logs)
	}
}

func TestBuildOnDemandChannel(t *testing.T) {
	fake := logfake.New(t)
	a := fake.Build(map[string]any{"driver": "single", "path": "x.log"})
	a.WithContext(logfake.Context{"k": 1})
	b := fake.Build(map[string]any{"path": "x.log", "driver": "single"})
	if a != b {
		t.Fatal("equal configs should give one channel")
	}
	if len(b.CurrentContext()) != 0 {
		t.Errorf("context not cleared: %v", b.CurrentContext())
	}
	if !strings.HasPrefix(a.Name(), "ondemand::{") {
		t.Errorf("name = %q", a.Name())
	}
	if fake.Build(nil).Name() != "ondemand::{}" {
		t.Errorf("nil config name = %q", fake.Build(nil).Name())
	}
}

func TestContext(t *testing.T) {
	r := &recorder{}
	fake := logfake.New(r)
	ch := fake.Channel("c")
	ch.WithContext(logfake.Context{"a": 1, "b": 2}).WithContext(logfake.Context{"b": 3})
	ch.AssertCurrentContext(logfake.Context{"a": 1, "b": 3})
	ch.AssertCurrentContext(logfake.Context{"a": 1.0, "b": 3.0}) // numbers match by JSON form
	ch.AssertCurrentContextFunc(func(c logfake.Context) bool { return c["a"] == 1 })
	if len(r.failures) != 0 {
		t.Fatalf("unexpected failures %q", r.failures)
	}

	ch.Info("x", "b", 9, "z", 0)
	e := ch.Logs()[0]
	if e.Context["a"] != 1 || e.Context["b"] != int64(9) || e.Context["z"] != int64(0) {
		t.Errorf("entry context = %#v", e.Context)
	}

	ch.AssertCurrentContext(logfake.Context{"a": 2})
	want := `Expected to find the context [{"a":2}] in the [c] channel. Found [{"a":1,"b":3}] instead.`
	if got := r.only(t); got != want {
		t.Errorf("message = %q, want %q", got, want)
	}
	r.failures = nil
	ch.AssertCurrentContextFunc(func(logfake.Context) bool { return false })
	if got := r.only(t); got != `Unexpected context found in the [c] channel. Found [{"a":1,"b":3}].` {
		t.Errorf("message = %q", got)
	}

	ch.WithoutContext()
	r.failures = nil
	ch.AssertCurrentContext(nil)
	ch.AssertCurrentContext(logfake.Context{})
	if len(r.failures) != 0 {
		t.Errorf("empty context: %q", r.failures)
	}
}

func TestContextOfLinesIsASnapshot(t *testing.T) {
	fake := logfake.New(t)
	ch := fake.Channel("c").WithContext(logfake.Context{"a": 1})
	ch.Info("one")
	ch.WithContext(logfake.Context{"a": 2})
	ch.Info("two")
	logs := ch.Logs()
	if logs[0].Context["a"] != 1 || logs[1].Context["a"] != 2 {
		t.Errorf("logs = %+v", logs)
	}
}

func TestForgetting(t *testing.T) {
	r := &recorder{}
	fake := logfake.New(r)
	fake.Channel("c").Info("before")
	fake.Channel("c").WithContext(logfake.Context{"k": 1})

	fake.AssertChannelIsCurrentlyForgotten("c")
	if got := r.only(t); got != "Expected to find the [c] channel to be forgotten. It was not." {
		t.Errorf("message = %q", got)
	}
	r.failures = nil
	fake.Channel("c").AssertWasNotForgotten().AssertWasForgottenTimes(0)

	fake.ForgetChannel("c")
	fake.AssertChannelIsCurrentlyForgotten("c")
	if len(r.failures) != 0 {
		t.Fatalf("unexpected failures %q", r.failures)
	}
	if !fake.Channels()["c"].IsCurrentlyForgotten() || fake.Channels()["c"].TimesForgotten() != 1 {
		t.Error("forget state")
	}
	if len(fake.Channels()["c"].CurrentContext()) != 0 {
		t.Error("forget clears the context")
	}

	// Resolving the channel remembers it, and lines record the count.
	ch := fake.Channel("c")
	ch.Info("after")
	fake.AssertChannelIsCurrentlyForgotten("c")
	if got := r.only(t); got != "Expected to find the [c] channel to be forgotten. It was not." {
		t.Errorf("message = %q", got)
	}
	logs := ch.Logs()
	if logs[0].TimesChannelForgotten != 0 || logs[1].TimesChannelForgotten != 1 {
		t.Errorf("logs = %+v", logs)
	}

	r.failures = nil
	fake.ForgetChannel("c")
	ch.AssertWasForgotten().AssertWasForgottenTimes(2)
	if len(r.failures) != 0 {
		t.Fatalf("unexpected failures %q", r.failures)
	}
	ch.AssertWasForgottenTimes(5)
	if got := r.only(t); got != "Expected the [c] channel to be forgotten [5] times. It was forgotten [2] times." {
		t.Errorf("message = %q", got)
	}
	r.failures = nil
	ch.AssertWasNotForgotten()
	if got := r.only(t); !strings.Contains(got, "to be forgotten [0] times. It was forgotten [2] times.") {
		t.Errorf("message = %q", got)
	}
	r.failures = nil
	fake.Channel("never").AssertWasForgotten()
	if got := r.only(t); got != "Expected the [never] channel to be forgotten at least once. It was forgotten [0] times." {
		t.Errorf("message = %q", got)
	}
	r.failures = nil
	fake.AssertChannelIsCurrentlyForgotten("missing")
	r.only(t)
}

func TestForgetDefaultChannel(t *testing.T) {
	r := &recorder{}
	fake := logfake.New(r)
	fake.ForgetChannel("")
	fake.AssertChannelIsCurrentlyForgotten("null")
	// The mixin resolves the channel first, so it counts but is remembered.
	fake.AssertWasForgotten().AssertWasForgottenTimes(1)
	fake.AssertWasNotForgotten()
	if got := r.only(t); !strings.Contains(got, "[null]") {
		t.Errorf("message = %q", got)
	}
}

func TestSharedContext(t *testing.T) {
	r := &recorder{}
	fake := logfake.New(r)
	early := fake.Channel("early")
	fake.ShareContext(logfake.Context{"app": "x"})
	late := fake.Channel("late")
	fake.ShareContext(logfake.Context{"env": "test"})

	fake.AssertHasSharedContext(logfake.Context{"app": "x", "env": "test"})
	fake.AssertHasSharedContextFunc(func(c logfake.Context) bool { return c["app"] == "x" })
	early.AssertCurrentContext(logfake.Context{"app": "x", "env": "test"})
	late.AssertCurrentContext(logfake.Context{"app": "x", "env": "test"})
	if len(r.failures) != 0 {
		t.Fatalf("unexpected failures %q", r.failures)
	}
	late.Info("l")
	if late.Logs()[0].Context["env"] != "test" {
		t.Errorf("shared not on line: %+v", late.Logs()[0])
	}
	// A stack is not given shared context.
	if got := fake.Stack([]string{"a"}, "").CurrentContext(); len(got) != 0 {
		t.Errorf("stack context = %v", got)
	}

	fake.AssertHasSharedContext(logfake.Context{"app": "y"})
	if got := r.only(t); got != "Expected shared context was not found." {
		t.Errorf("message = %q", got)
	}
	r.failures = nil
	fake.AssertHasSharedContextFunc(func(logfake.Context) bool { return false }, "nope")
	if got := r.only(t); got != "nope" {
		t.Errorf("message = %q", got)
	}
	if fake.SharedContext()["app"] != "x" {
		t.Error("SharedContext")
	}
}

func TestChannelContextMerges(t *testing.T) {
	fake := logfake.New(t)
	fake.ShareContext(logfake.Context{"s": 1})
	fake.Logger().Info("x")
	if fake.Logs()[0].Context["s"] != 1 {
		t.Errorf("default channel missing shared context: %+v", fake.Logs()[0])
	}
}

func TestMixinContextOnDefaultChannel(t *testing.T) {
	r := &recorder{}
	fake := logfake.New(r)
	fake.WithContext(logfake.Context{"a": 1})
	fake.AssertCurrentContext(logfake.Context{"a": 1})
	fake.AssertCurrentContextFunc(func(c logfake.Context) bool { return c["a"] == 1 })
	fake.WithoutContext()
	fake.AssertCurrentContext(nil)
	fake.Info("i")
	fake.Debug("d")
	fake.Notice("n")
	fake.Warning("w")
	fake.Error("e")
	fake.Critical("c")
	fake.Alert("a")
	fake.Emergency("m")
	fake.Log(slog.LevelInfo, "l")
	fake.AssertLoggedTimes(func(logfake.Entry) bool { return true }, 9)
	if len(r.failures) != 0 {
		t.Fatalf("unexpected failures %q", r.failures)
	}
}

func TestDump(t *testing.T) {
	var buf bytes.Buffer
	fake := logfake.New(t).SetOutput(&buf)
	fake.Channel("a").Info("keep", "k", 1)
	fake.Channel("b").Info("drop")

	fake.Channel("a").Dump(nil)
	out := buf.String()
	for _, want := range []string{`"message": "keep"`, `"channel": "a"`, `"level": "info"`, `"k": 1`, "times_channel_has_been_forgotten_at_time_of_writing_log"} {
		if !strings.Contains(out, want) {
			t.Errorf("dump lacks %s:\n%s", want, out)
		}
	}
	buf.Reset()
	fake.DumpAll(msg("drop"))
	if out := buf.String(); !strings.Contains(out, `"drop"`) || strings.Contains(out, `"keep"`) {
		t.Errorf("DumpAll:\n%s", out)
	}
	buf.Reset()
	fake.Dump(nil) // default channel is empty
	if strings.TrimSpace(buf.String()) != "[]" {
		t.Errorf("empty dump = %q", buf.String())
	}
}

func TestDumpUnmarshalableFallsBack(t *testing.T) {
	var buf bytes.Buffer
	fake := logfake.New(t).SetOutput(&buf)
	fake.Logger().Info("x", "c", make(chan int))
	fake.Dump(nil)
	if !strings.Contains(buf.String(), "x") {
		t.Errorf("dump = %q", buf.String())
	}
}

func TestSetDefaultSwapsAndRestores(t *testing.T) {
	prev := slog.Default()
	fake := logfake.New(t)
	restore := fake.SetDefault()
	slog.Info("via default", "k", "v")
	restore()
	if slog.Default() != prev {
		t.Error("default not restored")
	}
	fake.AssertLogged(msg("via default"))
}

func TestChannelLoggerAndHandler(t *testing.T) {
	fake := logfake.New(t)
	ch := fake.Channel("c")
	ch.Logger().Info("direct")
	slog.New(ch.Handler()).Warn("again")
	if n := len(ch.Logs()); n != 2 {
		t.Errorf("logs = %d", n)
	}
	if got := ch.Logged(msg("again")); len(got) != 1 || got[0].Level != "warning" {
		t.Errorf("Logged = %+v", got)
	}
}

func TestLogsReturnsACopy(t *testing.T) {
	fake := logfake.New(t)
	fake.Logger().Info("x")
	logs := fake.Logs()
	logs[0].Message = "changed"
	if fake.Logs()[0].Message != "x" {
		t.Error("Logs exposed internal state")
	}
}

func TestConcurrentUse(t *testing.T) {
	fake := logfake.New(t)
	var wg sync.WaitGroup
	for i := range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			logger := fake.Logger().With("worker", i)
			for range 50 {
				logger.Info("work")
				fake.Channel("c").Info("c")
			}
			fake.ShareContext(logfake.Context{fmt.Sprint("k", i): i})
			fake.ForgetChannel("c")
		}()
	}
	wg.Wait()
	fake.AssertLoggedTimes(msg("work"), 1000)
	fake.Channel("c").AssertLoggedTimes(msg("c"), 1000)
}
