package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"runtime/debug"
	"time"
)

// Func is a start or stop callback. It can take a context or not, and return an error or not.
//
// A stop callback's context ends at its time limit. One without a context can't tell, but the app still moves on.
type Func interface {
	func() | func() error | func(ctx context.Context) | func(ctx context.Context) error
}

type (
	// Part is one part of an app, for App.Group. Create it with Go, Service, or OnStop.
	Part struct {
		*part
	}

	runFunc func(ctx context.Context) error

	// part is the internal state of a Part. Go sets run, Service sets start and stop, and OnStop sets only stop.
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

// Go creates a Part that executes run in the background. Its context is canceled on shutdown. If run returns before
// that, with or without an error, the app stops. Go panics if run is nil.
func Go(name string, run func(ctx context.Context) error, opts ...PartOption) Part {
	return newPart(
		&part{
			name: name,
			run:  toRunFunc(name, run),
		}, opts,
	)
}

// Service creates a Part that is started with the start callback and stopped with the stop callback. It panics if
// either is nil.
//
// If start takes a context, that context lasts until the part has stopped.
func Service[Start, Stop Func](name string, start Start, stop Stop, opts ...PartOption) Part {
	return newPart(
		&part{
			name:  name,
			start: toRunFunc(name, start),
			stop:  toRunFunc(name, stop),
		}, opts,
	)
}

// OnStop creates a Part from something that is already open and needs to be closed when the app shuts down, such as a
// database. It panics if stop is nil.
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

// toRunFunc converts any Func to a runFunc that returns panics as errors with a stack trace. It panics if f is nil.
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

// begin starts the part. Its context ignores ctx's cancellation, so that a stop signal doesn't cancel every part at
// once, but stopping cancels a start that is still going.
//
// If run returns before the part is told to stop, begin calls ended with the reason. When ended returns true, the app
// already has the error, so end doesn't return it again.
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

// end stops the part and waits until it has stopped or ctx ends.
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
