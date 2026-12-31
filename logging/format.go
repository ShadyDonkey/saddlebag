package logging

import (
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"
	"time"

	"github.com/lmittmann/tint"
)

// Format is how each log line is written.
type Format byte

const (
	// JSON writes an object per line and is the default.
	JSON Format = iota
	// Text writes key=value pairs.
	Text
	// Pretty uses tint to write prettified log lines.
	Pretty
)

var formats = map[Format]func(w io.Writer, opts *slog.HandlerOptions) slog.Handler{
	JSON:   newJSON,
	Text:   newText,
	Pretty: newPretty,
}

// String returns the format's name, such as "json".
func (f Format) String() string {
	switch f {
	case JSON:
		return "json"
	case Text:
		return "text"
	case Pretty:
		return "pretty"
	default:
		return fmt.Sprintf("Format(%d)", byte(f))
	}
}

// UnmarshalText accepts JSON, text, and pretty, in upper or lower case.
func (f *Format) UnmarshalText(text []byte) error {
	for format := range formats {
		if strings.EqualFold(string(text), format.String()) {
			*f = format

			return nil
		}
	}

	return fmt.Errorf("logging: unknown format %q: use json, text, or pretty", text)
}

func newJSON(w io.Writer, opts *slog.HandlerOptions) slog.Handler {
	return slog.NewJSONHandler(w, opts)
}

func newText(w io.Writer, opts *slog.HandlerOptions) slog.Handler {
	return slog.NewTextHandler(w, opts)
}

func newPretty(w io.Writer, opts *slog.HandlerOptions) slog.Handler {
	return tint.NewTextHandler(
		w, &tint.Options{
			AddSource:   opts.AddSource,
			Level:       opts.Level,
			ReplaceAttr: opts.ReplaceAttr,
			TimeFormat:  time.TimeOnly,
			NoColor:     noColor(w),
		},
	)
}

func noColor(w io.Writer) bool {
	// https://no-color.org/
	if os.Getenv("NO_COLOR") != "" {
		return true
	}

	file, ok := w.(*os.File)
	if !ok {
		return true
	}

	info, err := file.Stat()

	return err != nil || info.Mode()&os.ModeCharDevice == 0
}
