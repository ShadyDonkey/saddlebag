package lifecycle

import (
	"log/slog"
	"time"
)

const (
	// DefaultStopTimeout is how long each part has to stop, unless WithStopTimeout changes it.
	DefaultStopTimeout = 5 * time.Second

	// NoLimit turns a time limit off.
	NoLimit time.Duration = -1
)

type (
	// Option configures an App.
	Option interface {
		applyToApp(*App)
	}

	// PartOption configures a Part.
	PartOption interface {
		applyToPart(*part)
	}

	// StopTimeout is what WithStopTimeout returns. It works as an Option and as a PartOption.
	StopTimeout time.Duration

	appOption func(*App)
)

// WithStopTimeout limits how long stopping a part may take. Use it on New for every part, or on a single part to
// override the app-wide limit.
//
// Zero keeps the default. NoLimit turns the limit off, but then one stuck part can keep the app from ever ending.
func WithStopTimeout(limit time.Duration) StopTimeout {
	return StopTimeout(limit)
}

// WithTotalTimeout limits how long stopping all parts may take. There is no limit by default, and zero or NoLimit also
// mean no limit.
//
// When time runs out, parts still waiting for their turn are never stopped, and the error from Run names them.
func WithTotalTimeout(limit time.Duration) Option {
	return appOption(
		func(a *App) {
			a.totalTimeout = limit
		},
	)
}

// WithLogger logs starts and stops at debug level and problems at error level. Nothing is logged by default, or if
// logger is nil.
func WithLogger(logger *slog.Logger) Option {
	return appOption(
		func(a *App) {
			if logger != nil {
				a.logger = logger
			}
		},
	)
}

func (o appOption) applyToApp(a *App) {
	o(a)
}

func (t StopTimeout) applyToApp(a *App) {
	if t != 0 {
		a.stopTimeout = time.Duration(t)
	}
}

func (t StopTimeout) applyToPart(p *part) {
	p.stopTimeout = time.Duration(t)
}
