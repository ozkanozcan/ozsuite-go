package logviewer

import (
	"os"
	"strings"
	"testing"
)

func parse(t *testing.T, s string) []Entry {
	t.Helper()
	got, err := ParseEntries(strings.NewReader(s))
	if err != nil {
		t.Fatal(err)
	}

	return got
}

func TestParseLaravelFixture(t *testing.T) {
	f, err := os.Open("testdata/laravel.log")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	got, err := ParseEntries(f)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("entries = %d", len(got))
	}
	e := got[0]
	if e.Level != "error" || e.Env != "local" || e.Date != "2018-09-05 20:20:51" || e.Format != FormatLaravel || e.Line != 1 {
		t.Errorf("entry = %+v", e)
	}
	if !strings.HasPrefix(e.Message, `The "--versio" option does not exist.`) {
		t.Errorf("message = %q", e.Message)
	}
	if !strings.HasPrefix(e.Stack, "[stacktrace]\n#0 /x/y/z/vendor/symfony/console") || strings.HasSuffix(e.Stack, "\n") {
		t.Errorf("stack = %q", e.Stack)
	}
	if e.Time.IsZero() || e.Time.Year() != 2018 {
		t.Errorf("time = %v", e.Time)
	}
}

func TestParseLaravelVariants(t *testing.T) {
	got := parse(t, strings.Join([]string{
		"[2026-12-03 10:00:00] production.WARNING: slow query in /app/Db.php:42",
		"[2026-12-03 10:00:01+0100] local.INFO: with offset",
		"[2026-12-03T10:00:02.123456+00:00] local.debug: iso",
		"[2026-12-03 10:00:03] ERROR: no env",
		"[2026-12-03 10:00:04] local.BOGUS: not a level, so stack",
		"[2026-12-03 10:00:05] local.failed: job",
		"",
	}, "\r\n"))
	if len(got) != 5 {
		t.Fatalf("entries = %d: %+v", len(got), got)
	}
	if got[0].Message != "slow query" || got[0].InFile != "/app/Db.php:42" || got[0].Env != "production" || got[0].Level != "warning" {
		t.Errorf("0 = %+v", got[0])
	}
	if got[1].Date != "2026-12-03 10:00:01+0100" || got[1].Time.IsZero() {
		t.Errorf("1 = %+v", got[1])
	}
	if got[2].Level != "debug" || got[2].Time.IsZero() {
		t.Errorf("2 = %+v", got[2])
	}
	if got[3].Env != "" || got[3].Level != "error" || got[3].Stack != "[2026-12-03 10:00:04] local.BOGUS: not a level, so stack" {
		t.Errorf("3 = %+v", got[3])
	}
	if got[4].Level != "failed" || got[4].LevelClass() != "warning" || got[4].LevelIcon() != "exclamation-triangle" {
		t.Errorf("4 = %+v", got[4])
	}
}

func TestParseSlogText(t *testing.T) {
	got := parse(t, `time=2026-12-03T10:00:00.123+01:00 level=ERROR msg="payment \"failed\"" order=42 note="two words" err=boom
	at handler.go:12
time=2026-12-03T10:00:01.000+01:00 level=WARN msg=plain
time=2026-12-03T10:00:02.000+01:00 level=ERROR+4 msg=high
time=2026-12-03T10:00:03.000+01:00 level=NOPE msg=x
`)
	if len(got) != 3 {
		t.Fatalf("entries = %d: %+v", len(got), got)
	}
	e := got[0]
	if e.Format != FormatText || e.Level != "error" || e.Message != `payment "failed"` || e.Date != "2026-12-03 10:00:00" {
		t.Errorf("0 = %+v", e)
	}
	if e.Extra != `order=42 note="two words" err=boom` {
		t.Errorf("extra = %q", e.Extra)
	}
	if e.Stack != "\tat handler.go:12" {
		t.Errorf("stack = %q", e.Stack)
	}
	if got[1].Level != "warning" || got[1].Message != "plain" {
		t.Errorf("1 = %+v", got[1])
	}
	if got[2].Level != "error" || !strings.Contains(got[2].Stack, "NOPE") {
		t.Errorf("2 = %+v", got[2])
	}
}

func TestParseJSON(t *testing.T) {
	got := parse(t, `{"time":"2026-12-03T09:00:00Z","level":"error","message":"boom","context":{"user":7},"request_id":"abc","empty":{}}
{"message":"monolog","context":{},"level":200,"level_name":"INFO","channel":"local","datetime":"2026-12-03T10:00:00.000000+00:00","extra":{}}
{"level":"nope","message":"x"}
{not json
`)
	if len(got) != 2 {
		t.Fatalf("entries = %d: %+v", len(got), got)
	}
	e := got[0]
	if e.Format != FormatJSON || e.Level != "error" || e.Message != "boom" || e.Date != "2026-12-03 09:00:00" {
		t.Errorf("0 = %+v", e)
	}
	if e.Extra != `context={"user":7} request_id=abc` {
		t.Errorf("extra = %q", e.Extra)
	}
	if got[1].Level != "info" || got[1].Env != "local" || got[1].Extra != "" {
		t.Errorf("1 = %+v", got[1])
	}
	if !strings.Contains(got[1].Stack, "level\":\"nope") {
		t.Errorf("stack = %q", got[1].Stack)
	}
}

func TestParseMixedAndPlain(t *testing.T) {
	got := parse(t, "preamble line\n[2026-12-03 10:00:00] local.INFO: a\n"+`time=2026-12-03T10:00:01Z level=INFO msg=b`+"\n")
	if len(got) != 2 || got[0].Message != "a" || got[1].Message != "b" {
		t.Errorf("mixed = %+v", got)
	}

	plain := parse(t, "just text\nmore text\n")
	if len(plain) != 2 || plain[0].Format != FormatPlain || plain[1].Date != "2" || plain[1].Level != "" || plain[1].Message != "more text" {
		t.Errorf("plain = %+v", plain)
	}
	if got := parse(t, ""); len(got) != 0 {
		t.Errorf("empty = %+v", got)
	}
	// A very long line is not cut off.
	long := strings.Repeat("x", 200000)
	if got := parse(t, "[2026-12-03 10:00:00] local.INFO: "+long); len(got) != 1 || len(got[0].Message) != 200000 {
		t.Error("long line")
	}
}

func TestLevels(t *testing.T) {
	if len(Levels()) != 10 || Levels()[0] != "debug" {
		t.Errorf("levels = %v", Levels())
	}
	for in, want := range map[string]string{"WARN": "warning", "Error": "error", "INFO+2": "info", "emergency": "emergency", " notice ": "notice"} {
		if got, ok := NormalizeLevel(in); !ok || got != want {
			t.Errorf("NormalizeLevel(%q) = %q, %v", in, got, ok)
		}
	}
	if _, ok := NormalizeLevel("fatal"); ok {
		t.Error("fatal is not a level")
	}
	if LevelClass("critical") != "danger" || LevelClass("notice") != "info" || LevelClass("x") != "" || LevelIcon("x") != "" || LevelIcon("debug") != "info-circle" {
		t.Error("class/icon")
	}
}
