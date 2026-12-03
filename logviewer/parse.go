package logviewer

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Format names the line format an [Entry] was read from.
type Format string

const (
	// FormatLaravel is the classic Laravel (Monolog) line:
	// "[2026-12-03 10:00:00] local.ERROR: message {context}".
	FormatLaravel Format = "laravel"
	// FormatText is the line of Go's slog text handler, which Laravel Go writes
	// to its daily file channel by default:
	// `time=2026-12-03T10:00:00.000+01:00 level=ERROR msg="message" key=value`.
	FormatText Format = "text"
	// FormatJSON is one JSON object per line: Laravel Go's JSON channel
	// ({"time":...,"level":"error","message":...}) or Monolog's JSON formatter.
	FormatJSON Format = "json"
	// FormatPlain marks a line of a file with no recognizable entries at all.
	// Every line of such a file becomes one entry, with no level.
	FormatPlain Format = "plain"
)

// Entry is one log entry: its header line and the lines that follow it.
type Entry struct {
	// Line is the 1-based line number of the entry's header line.
	Line int
	// Date is the entry's time as written in the log (for slog and JSON lines
	// reformatted as "2006-01-02 15:04:05"), or the line number for a
	// [FormatPlain] entry.
	Date string
	// Time is Date parsed, or the zero time when it could not be parsed.
	Time time.Time
	// Env is the environment or channel in front of the level ("local" in
	// "local.ERROR"), when the line has one.
	Env string
	// Level is one of [Levels], or "" for a [FormatPlain] entry.
	Level string
	// Message is the message of the header line. For a classic Laravel line it
	// includes the trailing JSON context, as in the original package.
	Message string
	// InFile is the " in /path/file.php:12" suffix some messages end with, without " in ".
	InFile string
	// Extra holds the key=value attributes of an slog line or the extra fields
	// of a JSON line, in a stable order.
	Extra string
	// Stack is everything after the header line up to the next entry, with
	// leading blank lines and the trailing newline removed.
	Stack string
	// Format is the line format of the header.
	Format Format
}

// LevelClass returns the severity group of the entry's level, see [LevelClass].
func (e Entry) LevelClass() string { return LevelClass(e.Level) }

// LevelIcon returns the icon name of the entry's level, see [LevelIcon].
func (e Entry) LevelIcon() string { return LevelIcon(e.Level) }

var (
	laravelHeader = regexp.MustCompile(`^\[(\d{4}-\d{2}-\d{2}[ T]\d{2}:\d{2}:\d{2}(?:\.\d+)?(?:[+-]\d{2}:?\d{2}|Z)?)\]\s*(?:([\w-]+)\.)?([A-Za-z]+):\s?(.*)$`)
	inFileSuffix  = regexp.MustCompile(`^(.*?) in (\S.*?:\d+)$`)
)

// ParseEntries reads a log and returns its entries in file order (oldest
// first). It understands the classic Laravel line, slog text lines and JSON
// lines, mixed in one file. A line that is not an entry header belongs to the
// entry above it as stack; lines before the first header are dropped. When the
// log has no header at all, every line becomes one [FormatPlain] entry. An
// empty log gives no entries.
func ParseEntries(r io.Reader) ([]Entry, error) {
	br := bufio.NewReader(r)
	var (
		entries []Entry
		lines   []string
		stack   []string
		current = -1
	)
	flush := func() {
		if current >= 0 {
			entries[current].Stack = joinStack(stack)
		}
		stack = stack[:0]
	}

	for n := 1; ; n++ {
		line, err := br.ReadString('\n')
		if err != nil && !errors.Is(err, io.EOF) {
			return nil, err
		}
		if line == "" {
			break
		}
		line = strings.TrimRight(line, "\r\n")
		lines = append(lines, line)

		if e, ok := parseHeader(line); ok {
			flush()
			e.Line = n
			entries = append(entries, e)
			current = len(entries) - 1
		} else if current >= 0 {
			stack = append(stack, line)
		}
		if err != nil {
			break
		}
	}
	flush()

	if len(entries) == 0 {
		return plainEntries(lines), nil
	}

	return entries, nil
}

func plainEntries(lines []string) []Entry {
	out := make([]Entry, 0, len(lines))
	for i, line := range lines {
		out = append(out, Entry{Line: i + 1, Date: strconv.Itoa(i + 1), Message: line, Format: FormatPlain})
	}

	return out
}

func joinStack(lines []string) string {
	start := 0
	for start < len(lines) && strings.TrimSpace(lines[start]) == "" {
		start++
	}
	end := len(lines)
	for end > start && strings.TrimSpace(lines[end-1]) == "" {
		end--
	}

	return strings.Join(lines[start:end], "\n")
}

func parseHeader(line string) (Entry, bool) {
	switch {
	case strings.HasPrefix(line, "["):
		return parseLaravel(line)
	case strings.HasPrefix(line, "time="):
		return parseText(line)
	case strings.HasPrefix(line, "{"):
		return parseJSON(line)
	}

	return Entry{}, false
}

func parseLaravel(line string) (Entry, bool) {
	m := laravelHeader.FindStringSubmatch(line)
	if m == nil {
		return Entry{}, false
	}
	level, ok := NormalizeLevel(m[3])
	if !ok {
		return Entry{}, false
	}
	e := Entry{Date: m[1], Time: parseTime(m[1]), Env: m[2], Level: level, Message: m[4], Format: FormatLaravel}
	if s := inFileSuffix.FindStringSubmatch(m[4]); s != nil {
		e.Message, e.InFile = s[1], s[2]
	}

	return e, true
}

func parseText(line string) (Entry, bool) {
	var (
		e     = Entry{Format: FormatText}
		extra []string
		have  struct{ time, level bool }
	)
	rest := line
	for {
		rest = strings.TrimLeft(rest, " ")
		if rest == "" {
			break
		}
		eq := strings.IndexByte(rest, '=')
		sp := strings.IndexByte(rest, ' ')
		if eq <= 0 || (sp >= 0 && sp < eq) {
			// A stray word that is not a key=value pair.
			if sp < 0 {
				extra = append(extra, rest)
				break
			}
			extra = append(extra, rest[:sp])
			rest = rest[sp:]
			continue
		}
		key := rest[:eq]
		raw, value, tail := splitValue(rest[eq+1:])
		rest = tail
		switch key {
		case "time":
			e.Time, e.Date, have.time = parseTextTime(value), value, true
		case "level":
			if l, ok := NormalizeLevel(value); ok {
				e.Level, have.level = l, true
			}
		case "msg":
			e.Message = value
		default:
			extra = append(extra, key+"="+raw)
		}
	}
	if !have.time || !have.level {
		return Entry{}, false
	}
	if !e.Time.IsZero() {
		e.Date = e.Time.Format("2006-01-02 15:04:05")
	}
	e.Extra = strings.Join(extra, " ")

	return e, true
}

// splitValue reads one slog value from the start of s. It returns the raw text
// (with quotes), the unquoted value and the rest of s.
func splitValue(s string) (raw, value, rest string) {
	if strings.HasPrefix(s, `"`) {
		for i := 1; i < len(s); i++ {
			switch s[i] {
			case '\\':
				i++
			case '"':
				raw = s[:i+1]
				if v, err := strconv.Unquote(raw); err == nil {
					return raw, v, s[i+1:]
				}

				return raw, raw[1 : len(raw)-1], s[i+1:]
			}
		}

		return s, s, ""
	}
	end := strings.IndexByte(s, ' ')
	if end < 0 {
		end = len(s)
	}

	return s[:end], s[:end], s[end:]
}

func parseJSON(line string) (Entry, bool) {
	var obj map[string]any
	dec := json.NewDecoder(strings.NewReader(line))
	dec.UseNumber()
	if err := dec.Decode(&obj); err != nil || dec.More() {
		return Entry{}, false
	}

	used := map[string]bool{}
	pick := func(keys ...string) (any, bool) {
		for _, k := range keys {
			if v, ok := obj[k]; ok {
				used[k] = true

				return v, true
			}
		}

		return nil, false
	}

	e := Entry{Format: FormatJSON}
	if v, ok := pick("level_name", "level", "severity"); ok {
		e.Level = jsonLevel(v)
	}
	if e.Level == "" {
		return Entry{}, false
	}
	// Monolog sends both level (a number) and level_name.
	used["level"], used["level_name"] = true, true

	if v, ok := pick("message", "msg"); ok {
		e.Message = scalar(v)
	}
	if v, ok := pick("time", "timestamp", "datetime", "@timestamp", "ts"); ok {
		e.Date = scalar(v)
		if e.Time = parseTextTime(e.Date); !e.Time.IsZero() {
			e.Date = e.Time.Format("2006-01-02 15:04:05")
		}
	}
	if v, ok := pick("channel", "env"); ok {
		e.Env = scalar(v)
	}

	keys := make([]string, 0, len(obj))
	for k, v := range obj {
		if !used[k] && !isEmptyJSON(v) {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, k+"="+scalar(obj[k]))
	}
	e.Extra = strings.Join(parts, " ")

	return e, true
}

func jsonLevel(v any) string {
	switch t := v.(type) {
	case string:
		l, _ := NormalizeLevel(t)

		return l
	case json.Number:
		if n, err := t.Int64(); err == nil {
			l, _ := monologLevel(int(n))

			return l
		}
	}

	return ""
}

func isEmptyJSON(v any) bool {
	switch t := v.(type) {
	case nil:
		return true
	case map[string]any:
		return len(t) == 0
	case []any:
		return len(t) == 0
	}

	return false
}

// scalar renders a JSON value as text: strings and numbers as they are,
// everything else as compact JSON.
func scalar(v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return t
	case json.Number:
		return t.String()
	}
	b, err := json.Marshal(v)
	if err != nil {
		return ""
	}

	return string(b)
}

var timeLayouts = []string{
	"2006-01-02 15:04:05",
	"2006-01-02 15:04:05-0700",
	"2006-01-02 15:04:05Z07:00",
	"2006-01-02T15:04:05",
	"2006-01-02T15:04:05.999999999",
	"2006-01-02 15:04:05.999999999",
	"2006-01-02T15:04:05.999999999Z07:00",
	"2006-01-02T15:04:05-0700",
	"2006-01-02T15:04:05.999999999-0700",
}

func parseTime(s string) time.Time {
	for _, layout := range timeLayouts {
		if t, err := time.Parse(layout, s); err == nil {
			return t
		}
	}

	return time.Time{}
}

func parseTextTime(s string) time.Time {
	if t, err := time.Parse(time.RFC3339Nano, s); err == nil {
		return t
	}

	return parseTime(s)
}
