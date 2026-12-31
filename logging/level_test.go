package logging

import (
	"log/slog"
	"testing"
)

func TestLevelUnmarshalText(t *testing.T) {
	for text, want := range map[string]slog.Level{
		"debug": slog.LevelDebug,
		"INFO":  slog.LevelInfo,
		"warn":  slog.LevelWarn,
		"Error": slog.LevelError,
	} {
		var level Level
		if err := level.UnmarshalText([]byte(text)); err != nil || level.Level() != want {
			t.Errorf("%q: got %v, %v", text, level, err)
		}
	}

	for _, text := range []string{"", "loud", "info+2"} {
		if err := new(Level).UnmarshalText([]byte(text)); err == nil {
			t.Errorf("%q: no error", text)
		}
	}
}
