package lifecycle

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"os"
	"os/signal"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

// The first signal.Notify in a program can't be inside synctest.
func init() {
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt)
	signal.Stop(signals)
}

type events struct {
	mu   sync.Mutex
	list []string
}

func (e *events) add(event string) {
	e.mu.Lock()
	defer e.mu.Unlock()

	e.list = append(e.list, event)
}

func (e *events) adds(event string) func() {
	return func() { e.add(event) }
}

func (e *events) check(t *testing.T, want ...string) {
	t.Helper()

	e.mu.Lock()
	defer e.mu.Unlock()

	if !slices.Equal(e.list, want) {
		t.Errorf("got %q, want %q", e.list, want)
	}
}

// server runs until it's told to stop, then takes a second to finish.
func (e *events) server(name string) func(context.Context) error {
	return func(ctx context.Context) error {
		<-ctx.Done()
		e.add(name + " stopping")
		time.Sleep(time.Second)
		e.add(name + " stopped")

		return ctx.Err()
	}
}

func wantError(t *testing.T, err error, parts ...string) {
	t.Helper()

	if err == nil {
		t.Fatal("no error")
	}

	for _, part := range parts {
		if strings.Count(err.Error(), part) != 1 {
			t.Errorf("%q doesn't have %q once", err, part)
		}
	}
}

// stopped returns a context that has already ended, so that Run stops at once.
func stopped(t *testing.T) context.Context {
	t.Helper()

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	return ctx
}

func stuck(context.Context) error {
	time.Sleep(time.Hour)

	return nil
}

func untilStopped(ctx context.Context) error {
	<-ctx.Done()

	return ctx.Err()
}

func TestStopsInReverse(t *testing.T) {
	synctest.Test(
		t, func(t *testing.T) {
			var e events

			app := New()
			app.OnStop("database", e.adds("database closed"))
			app.Service("jobs", e.adds("jobs started"), e.adds("jobs stopped"))
			app.Go("web", e.server("web"))

			ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
			defer cancel()

			if err := app.Run(ctx); err != nil {
				t.Error(err)
			}

			app.CleanupIfNotRun()

			e.check(t, "jobs started", "web stopping", "web stopped", "jobs stopped", "database closed")
		},
	)
}

func TestGroupStopsTogether(t *testing.T) {
	synctest.Test(
		t, func(t *testing.T) {
			var e events

			app := New()
			app.OnStop("database", e.adds("database closed"))
			app.Group("servers", Go("web", e.server("web")), Go("api", e.server("api")))

			ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
			defer cancel()

			began := time.Now()

			if err := app.Run(ctx); err != nil {
				t.Error(err)
			}

			if took := time.Since(began); took != time.Minute+time.Second {
				t.Errorf("took %s, so the servers didn't stop together", took)
			}

			slices.Sort(e.list[:2])
			slices.Sort(e.list[2:4])
			e.check(t, "api stopping", "web stopping", "api stopped", "web stopped", "database closed")
		},
	)
}

func TestFuncForms(t *testing.T) {
	synctest.Test(
		t, func(t *testing.T) {
			broken := errors.New("broken")

			app := New()
			app.OnStop("a", func() {})
			app.OnStop("b", func() error { return broken })
			app.OnStop("c", func(ctx context.Context) {
				if _, ok := ctx.Deadline(); !ok || ctx.Err() != nil {
					t.Error("stop needs a context that hasn't ended, with a time limit")
				}
			})
			app.OnStop("d", func(context.Context) error { return broken })

			err := app.Run(stopped(t))
			if !errors.Is(err, broken) {
				t.Errorf("got %v", err)
			}

			wantError(t, err, "lifecycle: b: failed to stop: broken", "lifecycle: d: failed to stop: broken")
		},
	)
}

func TestFailures(t *testing.T) {
	broken := errors.New("broken")
	fails := func() error { return broken }

	for name, test := range map[string]struct {
		add    func(*App)
		want   string
		isPart bool
	}{
		"fails to start": {
			add:    func(app *App) { app.Service("bad", fails, func() { t.Error("stopped a part that never started") }) },
			want:   "lifecycle: bad: failed to start: broken",
			isPart: true,
		},
		"fails while running": {
			add: func(app *App) {
				app.Go("bad", func(context.Context) error {
					time.Sleep(time.Second)

					return broken
				})
			},
			want:   "lifecycle: bad: broken",
			isPart: true,
		},
		"ends early": {
			add:  func(app *App) { app.Go("bad", func(context.Context) error { return nil }) },
			want: "lifecycle: bad: ended early",
		},
		"panics while running": {
			add:  func(app *App) { app.Go("bad", func(context.Context) error { panic("oh no") }) },
			want: "lifecycle: bad: panic: oh no",
		},
		"panics while starting": {
			add:  func(app *App) { app.Service("bad", func() { panic("oh no") }, func() {}) },
			want: "lifecycle: bad: failed to start: panic: oh no",
		},
	} {
		t.Run(
			name, func(t *testing.T) {
				synctest.Test(
					t, func(t *testing.T) {
						var e events

						app := New()
						app.OnStop("database", e.adds("database closed"))
						app.Service("jobs", func() {}, e.adds("jobs stopped"))
						test.add(app)
						app.OnStop("cache", e.adds("cache closed")) // already open, so it's always closed

						err := app.Run(t.Context())
						wantError(t, err, test.want)

						if test.isPart && !errors.Is(err, broken) {
							t.Errorf("%v isn't the part's own error", err)
						}

						if strings.Contains(test.want, "panic") && !strings.Contains(err.Error(), "app_test.go") {
							t.Errorf("no stack trace in %v", err)
						}

						e.check(t, "cache closed", "jobs stopped", "database closed")
					},
				)
			},
		)
	}
}

func TestFailedStartSkipsLaterParts(t *testing.T) {
	app := New()
	app.Service("bad", func() error { return errors.New("broken") }, func() {})
	app.Service("later", func() { t.Error("started") }, func() { t.Error("stopped") })

	wantError(t, app.Run(t.Context()), "bad")
}

func TestStuckPartIsLeftBehind(t *testing.T) {
	for name, test := range map[string]struct {
		opts []Option
		part []PartOption
		want time.Duration
	}{
		"default":           {want: DefaultStopTimeout},
		"whole app":         {opts: []Option{WithStopTimeout(time.Minute)}, want: time.Minute},
		"empty setting":     {opts: []Option{WithStopTimeout(0)}, want: DefaultStopTimeout},
		"one part":          {part: []PartOption{WithStopTimeout(time.Minute)}, want: time.Minute},
		"no limit":          {part: []PartOption{WithStopTimeout(NoLimit)}, want: 0},
		"part beats app":    {[]Option{WithStopTimeout(NoLimit)}, []PartOption{WithStopTimeout(time.Second)}, time.Second},
		"total is no limit": {opts: []Option{WithTotalTimeout(NoLimit)}, want: DefaultStopTimeout},
	} {
		for form, add := range map[string]func(*App){
			"stop function": func(app *App) { app.OnStop("bad", stuck, test.part...) },
			"run function":  func(app *App) { app.Go("bad", stuck, test.part...) },
		} {
			t.Run(
				name+"/"+form, func(t *testing.T) {
					synctest.Test(
						t, func(t *testing.T) {
							var e events

							app := New(test.opts...)
							app.OnStop("database", e.adds("database closed"))
							add(app)

							ctx, cancel := context.WithTimeout(t.Context(), time.Nanosecond)
							defer cancel()

							began := time.Now()
							err := app.Run(ctx)
							took := time.Since(began).Truncate(time.Millisecond)

							if test.want == 0 {
								if err != nil || took < 59*time.Minute {
									t.Errorf("got %v after %s", err, took)
								}
							} else {
								wantError(t, err, "lifecycle: bad: still stopping after "+test.want.String())

								if took != test.want {
									t.Errorf("took %s, want %s", took, test.want)
								}
							}

							e.check(t, "database closed")
							time.Sleep(time.Hour) // lets the stuck function finish
						},
					)
				},
			)
		}
	}
}

func TestTotalTimeout(t *testing.T) {
	synctest.Test(
		t, func(t *testing.T) {
			app := New(WithTotalTimeout(7 * time.Second))
			app.OnStop("database", func() { t.Error("stopped after the total limit") })
			app.OnStop("bot", stuck)
			app.OnStop("web", stuck)

			began := time.Now()

			wantError(
				t, app.Run(stopped(t)),
				"web: still stopping after 5s", "bot: still stopping after 2s", "database: not stopped",
			)

			if took := time.Since(began); took != 7*time.Second {
				t.Errorf("took %s", took)
			}

			time.Sleep(time.Hour) // lets the stuck functions finish
		},
	)
}

func TestContexts(t *testing.T) {
	synctest.Test(
		t, func(t *testing.T) {
			type key struct{}

			var service context.Context

			app := New()
			app.Service(
				"jobs",
				func(ctx context.Context) { service = ctx },
				func(ctx context.Context) {
					if service.Err() != nil || ctx.Err() != nil {
						t.Error("a context ended before the part stopped")
					}

					if service.Value(key{}) != "value" || ctx.Value(key{}) != "value" {
						t.Error("a context lost its values")
					}
				},
			)

			ctx, cancel := context.WithTimeout(context.WithValue(t.Context(), key{}, "value"), time.Second)
			defer cancel()

			if err := app.Run(ctx); err != nil {
				t.Error(err)
			}

			if service.Err() == nil {
				t.Error("the service's context never ended")
			}
		},
	)
}

func TestStopWhileStarting(t *testing.T) {
	synctest.Test(
		t, func(t *testing.T) {
			var e events

			app := New()
			app.OnStop("database", e.adds("database closed"))
			app.Service("slow", untilStopped, func() { t.Error("stopped a part that never started") })
			app.Go("later", func(context.Context) error {
				t.Error("started")

				return nil
			})

			ctx, cancel := context.WithTimeout(t.Context(), time.Second)
			defer cancel()

			if err := app.Run(ctx); err != nil {
				t.Error(err)
			}

			e.check(t, "database closed")
		},
	)
}

func TestCleanupIfNotRun(t *testing.T) {
	var e events

	app := New()
	app.OnStop("database", e.adds("database closed"))
	app.OnStop("cache", e.adds("cache closed"))
	app.Service("jobs", e.adds("jobs started"), e.adds("jobs stopped"))

	app.CleanupIfNotRun()
	app.CleanupIfNotRun()

	e.check(t, "cache closed", "database closed")

	if err := app.Run(t.Context()); err == nil {
		t.Error("Run after CleanupIfNotRun: no error")
	}
}

func TestLogger(t *testing.T) {
	for level, want := range map[slog.Level][]string{
		slog.LevelDebug: {"starting", "part failed", "stopping", "stopped"},
		slog.LevelInfo:  {"part failed"},
	} {
		var out bytes.Buffer

		app := New(WithLogger(slog.New(slog.NewTextHandler(&out, &slog.HandlerOptions{Level: level}))))
		app.OnStop("database", func() {})
		app.Go("web", func(context.Context) error { return errors.New("broken") })

		wantError(t, app.Run(t.Context()), "broken")

		for _, msg := range []string{"starting", "part failed", "stopping", "stopped"} {
			if got := strings.Contains(out.String(), msg); got != slices.Contains(want, msg) {
				t.Errorf("level %s, %q: logged is %t in %s", level, msg, got, &out)
			}
		}
	}
}

func TestMisusePanics(t *testing.T) {
	for name, misuse := range map[string]func(){
		"nil function": func() { New().OnStop[func()]("database", nil) },
		"nil run":      func() { New().Go("web", nil) },
		"added too late": func() {
			app := New()
			app.CleanupIfNotRun()
			app.OnStop("database", func() {})
		},
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("%s: no panic", name)
				}
			}()

			misuse()
		}()
	}
}
