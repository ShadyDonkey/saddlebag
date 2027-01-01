package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"runtime/debug"
	"time"
)

// Func is a constraint for start and stop callbacks.
// It permits functions with no parameters or a context parameter,
// with either no return value or a single error return.
type Func interface {
	func() | func() error | func(ctx context.Context) | func(ctx context.Context) error
}

type (
	// Part is a managed component whose start, run, and/or stop functions are coordinated by an App.
	// It represents a long-running task, a service with start and stop hooks, or a stop-only hook,
	// depending on the constructor that created it.
	Part struct {
		*part
	}

	runFunc func(ctx context.Context) error

	// part is the internal state for a managed lifecycle component.
	// It coordinates starting, running, and stopping the component and records its outcome.
	part struct {
		name        string
		stopTimeout time.Duration
		run         runFunc
		start       runFunc
		stop        runFunc
		running     bool
		cancel      context.CancelFunc
		done        chan struct{}
		err         error
	}
)

// Go creates a Part that runs the given function in the background when started.
// The part is identified by name and configured by any provided opts.
// The run function receives a cancellable context and returns an error when it finishes.
// Go panics if run is nil; panics during execution are recovered as errors with a stack trace.
func Go(name string, run func(ctx context.Context) error, opts ...PartOption) Part {
	return newPart(
		&part{
			name: name,
			run:  toRunFunc(name, run),
		}, opts,
	)
}

// Service creates a Part with the given name and start and stop callbacks, applying any options.
// Start and stop may be func(), func() error, func(context.Context), or func(context.Context) error.
// Start runs synchronously when the Part begins, and stop runs when the Part ends.
// It panics if start or stop is nil.
func Service[Start, Stop Func](name string, start Start, stop Stop, opts ...PartOption) Part {
	return newPart(
		&part{
			name:  name,
			start: toRunFunc(name, start),
			stop:  toRunFunc(name, stop),
		}, opts,
	)
}

// OnStop returns a Part with only a stop hook and no start or run function.
// The stop function is called when stopping, with a context if it accepts one.
// Stop may return an error, which is propagated as the Part's stop error.
// The name identifies the Part; OnStop panics if stop is nil.
// Panics from stop are recovered as errors, and opts configure the Part.
func OnStop[Stop Func](name string, stop Stop, opts ...PartOption) Part {
	return newPart(
		&part{
			name:    name,
			stop:    toRunFunc(name, stop),
			running: true,
		}, opts,
	)
}

func newPart(p *part, opts []PartOption) Part {
	for _, opt := range opts {
		opt.applyToPart(p)
	}

	return Part{part: p}
}

// toRunFunc converts a supported Func to a runFunc for execution with a context.
// It adapts functions with no arguments and/or no error return to the runFunc signature.
// It panics if f is nil or unsupported, using name in the panic message.
// The returned runFunc recovers panics and returns them as errors with a stack trace.
func toRunFunc[F Func](name string, f F) runFunc {
	var run runFunc

	switch f := any(f).(type) {
	case func():
		if f != nil {
			run = func(context.Context) error { f(); return nil }
		}
	case func() error:
		if f != nil {
			run = func(context.Context) error { return f() }
		}
	case func(context.Context):
		if f != nil {
			run = func(ctx context.Context) error { f(ctx); return nil }
		}
	case func(context.Context) error:
		run = f
	}

	if run == nil {
		panic(fmt.Sprintf("lifecycle: %s has a nil function", name))
	}

	return func(ctx context.Context) (err error) {
		defer func() {
			if v := recover(); v != nil {
				err = fmt.Errorf("panic: %v\n\n%s", v, debug.Stack())
			}
		}()

		return run(ctx)
	}
}

// begin starts the part, returning immediately if it defines only stop and no start.
// It creates a cancellable context detached from ctx cancellation and stores its cancel function.
// If run is nil, it calls start synchronously and returns its error; stopping cancels the start context.
// Otherwise, it launches run in a goroutine, marks the part running, and closes done when run returns.
// A run error is stored, then cleared if caused by cancellation or if ended accepts it.
// If run returns nil unexpectedly, ended is called with an ended early error.
func (p *part) begin(ctx, stopping context.Context, ended func(error) bool) error {
	if p.stop != nil && p.start == nil {
		return nil
	}

	ctx, p.cancel = context.WithCancel(context.WithoutCancel(ctx))

	if p.run == nil {
		release := context.AfterFunc(stopping, p.cancel)
		defer release()

		if err := p.start(ctx); err != nil {
			p.cancel()

			return err
		}

		p.running = true

		return nil
	}

	p.running = true
	p.done = make(chan struct{})

	go func() {
		defer close(p.done)

		p.err = p.run(ctx)

		switch {
		case ctx.Err() != nil:
			if errors.Is(p.err, context.Canceled) {
				p.err = nil
			}
		case p.err != nil:
			if ended(p.err) {
				p.err = nil
			}
		default:
			_ = ended(errors.New("ended early"))
		}
	}()

	return nil
}

// end stops the part and wait until it has stopped or the ctx ends.
func (p *part) end(ctx context.Context) error {
	if p.cancel != nil {
		defer p.cancel()
	}

	if p.run != nil {
		p.cancel()

		select {
		case <-p.done:
			return p.err
		case <-ctx.Done():
			return ctx.Err()
		}
	}

	stopped := make(chan error, 1)

	go func() {
		stopped <- p.stop(ctx)
	}()

	select {
	case err := <-stopped:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}
