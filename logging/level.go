package logging

import (
	"fmt"
	"log/slog"
	"strings"
)

// Level is the least severe level to log.
type Level slog.Level

// These match slog's own levels.
const (
	Debug = Level(slog.LevelDebug)
	Info  = Level(slog.LevelInfo)
	Warn  = Level(slog.LevelWarn)
	Error = Level(slog.LevelError)
)

// Level makes Level a slog.Leveler.
func (l Level) Level() slog.Level {
	return slog.Level(l)
}

// String returns the level's name, such as "INFO".
func (l Level) String() string {
	return slog.Level(l).String()
}

// UnmarshalText accepts debug, info, warn, and error, in upper or lower case.
func (l *Level) UnmarshalText(text []byte) error {
	switch strings.ToLower(string(text)) {
	case "debug":
		*l = Debug
	case "info":
		*l = Info
	case "warn":
		*l = Warn
	case "error":
		*l = Error
	default:
		return fmt.Errorf("logging: unknown level %q: use debug, info, warn, or error", text)
	}

	return nil
}
