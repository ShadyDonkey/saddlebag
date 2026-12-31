package logging

import (
	"log/slog"
)

// Option changes how New sets up a logger.
type Option func(options *slog.HandlerOptions)

// WithSource adds the file and line of the code that logged.
func WithSource() Option {
	return func(o *slog.HandlerOptions) {
		o.AddSource = true
	}
}

// WithReplaceAttr calls replace on every attribute before it's written. Use it to rename, change, or hide values.
func WithReplaceAttr(replace func(groups []string, attr slog.Attr) slog.Attr) Option {
	return func(o *slog.HandlerOptions) {
		o.ReplaceAttr = replace
	}
}
