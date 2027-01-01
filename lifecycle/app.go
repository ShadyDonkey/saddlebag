package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"slices"
	"sync"
	"syscall"
	"time"
)

var errStopRequested = errors.New("stop requested")

// App coordinates the lifecycle of registered Parts.
// It starts Parts sequentially, waits until failure, cancellation, or a stop signal,
// then stops them and returns any joined errors.
type App struct {
	stopTimeout  time.Duration
	totalTimeout time.Duration
	logger       *slog.Logger

	mu    sync.Mutex
	used  bool
	steps [][]Part
}

// New creates an App with default stop timeout and discarded logger, then applies opts.
// Options can override the defaults, such as the logger and timeouts.
func New(opts ...Option) *App {
	app := &App{
		stopTimeout: DefaultStopTimeout,
		logger:      slog.New(slog.DiscardHandler),
	}

	for _, opt := range opts {
		opt.applyToApp(app)
	}

	return app
}

// Go adds a long-running part named name that executes run in the background.
// Its context is canceled on shutdown; a non-nil error from run triggers shutdown.
// Optional opts configure the part.
func (a *App) Go(name string, run func(ctx context.Context) error, opts ...PartOption) {
	a.add(Go(name, run, opts...))
}

// Service adds a named service part to the app.
// The service is started with the start callback and stopped with the stop callback.
// Both callbacks may accept a context and return an error, as allowed by Func.
// The given PartOptions configure the part.
func (a *App) Service[Start, Stop Func](name string, start Start, stop Stop, opts ...PartOption) {
	a.add(Service(name, start, stop, opts...))
}

// OnStop registers a stop-only part to be executed when the app shuts down.
// The stop callback accepts an optional context and may return an error.
// Parts are stopped in reverse order of registration.
// Opts may be used to configure the part.
func (a *App) OnStop[Stop Func](name string, stop Stop, opts ...PartOption) {
	a.add(OnStop(name, stop, opts...))
}

// Group adds parts to the App as a single step, prefixing each part's name with name + "/".
// Parts in a group are stopped together when their step is reached during shutdown.
func (a *App) Group(name string, parts ...Part) {
	for _, p := range parts {
		p.name = name + "/" + p.name
	}

	a.add(parts...)
}

// Run starts all registered parts and blocks until ctx is canceled, a stop signal
// is received, or a part fails, then stops the started parts and returns any
// startup, failure, or shutdown errors joined together. It may be called
// only once; later calls return an error.
func (a *App) Run(ctx context.Context) error {
	if !a.use() {
		return errors.New("lifecycle: Run was called after Run or Close")
	}

	stopping, requestStop := context.WithCancelCause(ctx)
	defer requestStop(nil)

	defer stopOnSignal(func() { requestStop(errStopRequested) })()

	var (
		failOnce sync.Once
		failure  error
	)

	fail := func(err error) (first bool) {
		failOnce.Do(
			func() {
				first = stopping.Err() == nil
				if first {
					failure = err

					requestStop(err)
				}
			},
		)

		return first
	}

	startErr := a.start(ctx, stopping, fail)
	<-stopping.Done()

	// This waits for a failure that is being saved, and ignores any later ones.
	failOnce.Do(func() {})

	return errors.Join(failure, startErr, a.stop(ctx))
}

// CleanupIfNotRun stops the App's registered parts with a background context if the App has not been used yet.
// It marks the App as used so Run cannot start afterwards, and it ignores any stop errors.
func (a *App) CleanupIfNotRun() {
	if a.use() {
		_ = a.stop(context.Background())
	}
}

// use marks the App as used under lock and reports whether it was the first call.
// It returns true only once; subsequent calls return false.
func (a *App) use() bool {
	a.mu.Lock()
	defer a.mu.Unlock()

	first := !a.used
	a.used = true

	return first
}

// add appends parts as a single new step and panics if the App has already been used.
// Parts within a step are stopped concurrently, in reverse step order.
func (a *App) add(parts ...Part) {
	a.mu.Lock()
	defer a.mu.Unlock()

	if a.used {
		panic("lifecycle: parts can't be added after Run or Close")
	}

	a.steps = append(a.steps, parts)
}

// start begins each registered part in order until stopping is canceled
// or a part fails to begin.
// It returns nil when stopping is canceled. Begin failures are wrapped
// with the part name and reported via fail, which logs the first failure;
// start returns the wrapped error only for a subsequent failure.
func (a *App) start(ctx, stopping context.Context, fail func(error) bool) error {
	for _, p := range slices.Concat(a.steps...) {
		if stopping.Err() != nil {
			return nil //nolint:nilerr // being asked to stop isn't a failure
		}

		if p.start != nil || p.run != nil {
			a.debug(ctx, "starting", p.name)
		}

		ended := func(err error) bool {
			err = fmt.Errorf("lifecycle: %s: %w", p.name, err)
			if !fail(err) {
				return false
			}

			a.logger.ErrorContext(ctx, "part failed", "part", p.name, "error", err)

			return true
		}

		err := p.begin(ctx, stopping, ended)
		if err == nil || (stopping.Err() != nil && errors.Is(err, context.Canceled)) {
			continue
		}

		err = fmt.Errorf("failed to start: %w", err)
		if !ended(err) {
			return fmt.Errorf("lifecycle: %s: %w", p.name, err)
		}

		break
	}

	return nil
}

// stop stops all running parts in reverse step order, concurrently within each step.
// The context is detached from cancellation and bounded by the total timeout.
// Failures are logged and returned joined together.
func (a *App) stop(ctx context.Context) error {
	ctx, cancel := withLimit(context.WithoutCancel(ctx), a.totalTimeout)
	defer cancel()

	var (
		mu       sync.Mutex
		problems []error
	)

	for _, step := range slices.Backward(a.steps) {
		var wg sync.WaitGroup

		for _, p := range step {
			if !p.running {
				continue
			}

			wg.Go(
				func() {
					if err := a.stopPart(ctx, p); err != nil {
						a.logger.ErrorContext(ctx, "part didn't stop cleanly", "part", p.name, "error", err)

						mu.Lock()
						defer mu.Unlock()

						problems = append(problems, err)
					}
				},
			)
		}

		wg.Wait()
	}

	return errors.Join(problems...)
}

// stopPart stops a single part using a context derived from total with the
// part's stop timeout applied, falling back to the App's stop timeout when unset.
// It returns an error without stopping the part if total is already done, reports
// the elapsed time if the stop deadline is exceeded, and wraps other stop failures.
func (a *App) stopPart(total context.Context, p Part) error {
	if total.Err() != nil {
		return fmt.Errorf("lifecycle: %s: not stopped, because the total time limit was reached", p.name)
	}

	limit := p.stopTimeout
	if limit == 0 {
		limit = a.stopTimeout
	}

	ctx, cancel := withLimit(total, limit)
	defer cancel()

	a.debug(ctx, "stopping", p.name)

	began := time.Now()

	if err := p.end(ctx); err != nil {
		if ctx.Err() != nil && errors.Is(err, context.DeadlineExceeded) {
			waited := time.Since(began).Round(time.Millisecond)

			return fmt.Errorf("lifecycle: %s: still stopping after %s: %w", p.name, waited, err)
		}

		return fmt.Errorf("lifecycle: %s: failed to stop: %w", p.name, err)
	}

	a.debug(ctx, "stopped", p.name)

	return nil
}

// debug logs msg together with the part name at debug level when debug logging is enabled for ctx.
func (a *App) debug(ctx context.Context, msg, part string) {
	if a.logger.Enabled(ctx, slog.LevelDebug) {
		a.logger.DebugContext(ctx, msg, "part", part)
	}
}

// stopOnSignal registers for SIGINT and SIGTERM and calls stop on the first signal received.
// The returned release function unregisters the signal channel and disables further handling.
// stop is called at most once, and only if a signal arrives before release is called.
func stopOnSignal(stop func()) (release func()) {
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM)

	done := make(chan struct{})

	go func() {
		select {
		case <-signals:
			signal.Stop(signals)
			stop()
		case <-done:
		}
	}()

	return func() {
		signal.Stop(signals)
		close(done)
	}
}

// withLimit returns a child context that is canceled when limit elapses or cancel is called.
// If limit is not positive, the returned context has no deadline.
// The caller must call the returned CancelFunc to release resources.
func withLimit(ctx context.Context, limit time.Duration) (context.Context, context.CancelFunc) {
	if limit <= 0 {
		return context.WithCancel(ctx)
	}

	return context.WithTimeout(ctx, limit)
}
