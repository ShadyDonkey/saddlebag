package logging

import (
	"fmt"
	"io"
	"log/slog"
)

// Config is an app's log settings. An empty Config logs info and above as JSON.
type Config struct {
	Level  Level  `config:"optional" env:"LEVEL"  json:"level"  toml:"level"  yaml:"level"`
	Format Format `config:"optional" env:"FORMAT" json:"format" toml:"format" yaml:"format"`
}

// New returns a logger that writes to an io.Writer
//
// It doesn't change slog's default logger. Call slog.SetDefault with the result if you want that.
func New(w io.Writer, cfg Config, opts ...Option) (*slog.Logger, error) {
	newHandler, ok := formats[cfg.Format]
	if !ok {
		return nil, fmt.Errorf("logging: unknown format: %d", cfg.Format)
	}

	o := slog.HandlerOptions{
		Level: cfg.Level,
	}

	for _, opt := range opts {
		opt(&o)
	}

	return slog.New(newHandler(w, &o)), nil
}
