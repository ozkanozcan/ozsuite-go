package logfake

import (
	"log/slog"
	"time"
)

// Levels beyond the four slog defines, spaced like slog's own so that a
// handler that only knows slog still orders them. They give the eight
// RFC 5424 names the PHP package records.
const (
	// LevelDebug is "debug".
	LevelDebug = slog.LevelDebug
	// LevelInfo is "info".
	LevelInfo = slog.LevelInfo
	// LevelNotice is "notice", between info and warning.
	LevelNotice slog.Level = slog.LevelInfo + 2
	// LevelWarning is "warning".
	LevelWarning = slog.LevelWarn
	// LevelError is "error".
	LevelError = slog.LevelError
	// LevelCritical is "critical", above error.
	LevelCritical slog.Level = slog.LevelError + 4
	// LevelAlert is "alert".
	LevelAlert slog.Level = slog.LevelError + 8
	// LevelEmergency is "emergency".
	LevelEmergency slog.Level = slog.LevelError + 12
)

// LevelName returns the lowercase name of a level: debug, info, notice,
// warning, error, critical, alert or emergency. A level between two names
// takes the lower one.
func LevelName(level slog.Level) string {
	switch {
	case level >= LevelEmergency:
		return "emergency"
	case level >= LevelAlert:
		return "alert"
	case level >= LevelCritical:
		return "critical"
	case level >= LevelError:
		return "error"
	case level >= LevelWarning:
		return "warning"
	case level >= LevelNotice:
		return "notice"
	case level >= LevelInfo:
		return "info"
	}

	return "debug"
}

// Context is the key-value data of a log line. A slog group becomes a nested
// Context.
type Context = map[string]any

// Entry is one captured log line.
type Entry struct {
	// Level is the lowercase level name, see [LevelName].
	Level string
	// SlogLevel is the level as slog saw it.
	SlogLevel slog.Level
	// Message is the log message.
	Message string
	// Context holds the channel's context at the time of writing merged with
	// the line's own attributes; the line's own win.
	Context Context
	// TimesChannelForgotten is how many times the channel had been forgotten
	// when the line was written.
	TimesChannelForgotten int
	// Channel is the name of the channel (or stack) that captured the line.
	Channel string
	// Time is the time of the record.
	Time time.Time
}

// ToMap returns the entry as a map with the keys of the PHP package's
// toArray: level, message, context, times_channel_has_been_forgotten_at_time_of_writing_log
// and channel.
func (e Entry) ToMap() map[string]any {
	return map[string]any{
		"level":   e.Level,
		"message": e.Message,
		"context": e.Context,
		"times_channel_has_been_forgotten_at_time_of_writing_log": e.TimesChannelForgotten,
		"channel": e.Channel,
	}
}
