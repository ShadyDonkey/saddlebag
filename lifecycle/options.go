package lifecycle

import (
	"log/slog"
	"time"
)

const (

	// DefaultStopTimeout is the default timeout used when stopping a part, equal to 5 seconds.
	DefaultStopTimeout = 5 * time.Second

	// NoLimit is a special value indicating that no timeout limit applies.
	NoLimit time.Duration = -1
)

type (

	// Option is a functional option for configuring an App.
	// Its implementations apply settings to an App during construction.
	Option interface {
		applyToApp(*App)
	}

	// PartOption is a functional option for configuring a Part.
	// Its implementations apply settings to a Part during construction.
	PartOption interface {
		applyToPart(*part)
	}

	// StopTimeout is an option that limits how long stopping a part may take.
	// As a PartOption, a non-zero value overrides the app-wide stop timeout.
	// As an Option, a non-zero value sets the app-wide default; zero leaves it unchanged.
	// A zero part timeout falls back to the app-wide value.
	StopTimeout time.Duration

	appOption func(*App)
)

// WithStopTimeout returns a StopTimeout that limits how long stopping a part may take.
// As a part option, a non-zero limit overrides the app-wide stop timeout.
// As an app option, a non-zero limit sets the app-wide default, while zero leaves it unchanged.
// A zero part limit falls back to the app-wide value.
func WithStopTimeout(limit time.Duration) StopTimeout {
	return StopTimeout(limit)
}

// WithTotalTimeout returns an Option that sets the maximum total duration allowed for stopping all parts.
// The limit covers the whole shutdown sequence, rather than being applied per part.
// When it expires, any parts not yet stopped are reported as not stopped.
func WithTotalTimeout(limit time.Duration) Option {
	return appOption(
		func(a *App) {
			a.totalTimeout = limit
		},
	)
}

// WithLogger returns an Option that sets the App's logger to the given logger.
// If logger is nil, the App's logger is left unchanged.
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
