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

// App starts Parts in order, waits until it's canceled, told to stop by a signal, or a part ends, then stops the Parts
// in reverse order.
type App struct {
	stopTimeout  time.Duration
	totalTimeout time.Duration
	logger       *slog.Logger

	mu    sync.Mutex
	used  bool
	steps [][]Part
}

// New creates an App. Without options, it uses DefaultStopTimeout for each part and logs nothing.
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

// Go adds a long-running part that executes run in the background. Its context is canceled on shutdown. If run returns
// before that, with or without an error, the app stops.
func (a *App) Go(name string, run func(ctx context.Context) error, opts ...PartOption) {
	a.add(Go(name, run, opts...))
}

// Service adds a part that is started with the start callback and stopped with the stop callback.
//
// If start takes a context, that context lasts until the part has stopped.
func (a *App) Service[Start, Stop Func](name string, start Start, stop Stop, opts ...PartOption) {
	a.add(Service(name, start, stop, opts...))
}

// OnStop adds something that is already open and needs to be closed when the app shuts down, such as a database.
func (a *App) OnStop[Stop Func](name string, stop Stop, opts ...PartOption) {
	a.add(OnStop(name, stop, opts...))
}

// Group adds parts that are stopped together. They still start in order. Each part's name is prefixed with name + "/".
func (a *App) Group(name string, parts ...Part) {
	for _, p := range parts {
		p.name = name + "/" + p.name
	}

	a.add(parts...)
}

// Run starts all parts and blocks until ctx is canceled, a stop signal is received, or a part fails or ends early. It
// then stops the started parts in reverse order and returns any startup, failure, or shutdown errors joined together.
//
// A panic in a part counts as a failure. A second signal ends the app immediately. Run may be called only once; later
// calls return an error.
func (a *App) Run(ctx context.Context) error {
	if !a.use() {
		return errors.New("lifecycle: Run was called after Run or CleanupIfNotRun")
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

// CleanupIfNotRun closes what OnStop added if Run was never called, such as when main returns early because of an
// error. After Run it does nothing, so it's safe to defer. Errors only go to the logger from WithLogger.
func (a *App) CleanupIfNotRun() {
	if a.use() {
		_ = a.stop(context.Background())
	}
}

// use marks the App as used and reports whether it was the first call.
func (a *App) use() bool {
	a.mu.Lock()
	defer a.mu.Unlock()

	first := !a.used
	a.used = true

	return first
}

// add appends parts as a single step and panics if the App has already been used.
func (a *App) add(parts ...Part) {
	a.mu.Lock()
	defer a.mu.Unlock()

	if a.used {
		panic("lifecycle: parts can't be added after Run or CleanupIfNotRun")
	}

	a.steps = append(a.steps, parts)
}

// start begins each part in order until stopping is canceled or a part fails to begin.
//
// The first failure is logged and passed to fail. start only returns an error if a part fails to begin when the app was
// already stopping for another reason.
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

// stop stops all running parts in reverse step order, and the parts within a step at the same time. It ignores ctx's
// cancellation and is limited by the total timeout. Failures are logged and returned joined together.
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

// stopPart stops a single part within its own time limit, or the App's if it has none. If total is already done, it
// returns an error without stopping the part.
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

func (a *App) debug(ctx context.Context, msg, part string) {
	if a.logger.Enabled(ctx, slog.LevelDebug) {
		a.logger.DebugContext(ctx, msg, "part", part)
	}
}

// stopOnSignal calls stop on the first SIGINT or SIGTERM. Go then handles signals as usual, so a second one ends the
// app immediately. Call release to stop listening.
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

// withLimit returns a child context that ends after limit, or has no deadline of its own if limit isn't positive.
func withLimit(ctx context.Context, limit time.Duration) (context.Context, context.CancelFunc) {
	if limit <= 0 {
		return context.WithCancel(ctx)
	}

	return context.WithTimeout(ctx, limit)
}
