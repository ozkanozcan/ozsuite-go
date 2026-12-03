package logviewer

import (
	"strconv"
	"strings"
)

// levels are the level names the viewer knows, in the order of the original
// package. "processed" and "failed" come from queue and job logs.
var levels = []string{"debug", "info", "notice", "warning", "error", "critical", "alert", "emergency", "processed", "failed"}

var levelClass = map[string]string{
	"debug": "info", "info": "info", "notice": "info", "processed": "info",
	"warning": "warning", "failed": "warning",
	"error": "danger", "critical": "danger", "alert": "danger", "emergency": "danger",
}

// Levels returns the known level names: debug, info, notice, warning, error,
// critical, alert, emergency, processed and failed.
func Levels() []string { return append([]string(nil), levels...) }

// LevelClass returns the severity group of a level: "info", "warning" or
// "danger" (the Bootstrap contextual names of the original package). An unknown
// level gives "".
func LevelClass(level string) string { return levelClass[strings.ToLower(level)] }

// LevelIcon returns the name of the icon of a level: "info-circle" or
// "exclamation-triangle". An unknown level gives "".
func LevelIcon(level string) string {
	switch LevelClass(level) {
	case "info":
		return "info-circle"
	case "warning", "danger":
		return "exclamation-triangle"
	}

	return ""
}

// NormalizeLevel maps a level name as written in a log line to one of
// [Levels]. It is case-insensitive, accepts the slog spellings "WARN" and
// "ERROR+4" (an offset is dropped), and returns false for an unknown name.
func NormalizeLevel(s string) (string, bool) {
	s = strings.ToLower(strings.TrimSpace(s))
	if i := strings.IndexAny(s, "+-"); i > 0 {
		if _, err := strconv.Atoi(s[i:]); err == nil {
			s = s[:i]
		}
	}
	if s == "warn" {
		s = "warning"
	}
	if _, ok := levelClass[s]; ok {
		return s, true
	}

	return "", false
}

// monologLevel maps the numeric levels of Monolog's JSON formatter.
func monologLevel(n int) (string, bool) {
	switch n {
	case 100:
		return "debug", true
	case 200:
		return "info", true
	case 250:
		return "notice", true
	case 300:
		return "warning", true
	case 400:
		return "error", true
	case 500:
		return "critical", true
	case 550:
		return "alert", true
	case 600:
		return "emergency", true
	}

	return "", false
}
