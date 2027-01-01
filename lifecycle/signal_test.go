//go:build unix

package lifecycle

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"syscall"
	"testing"
	"time"
)

// TestMain runs a small app instead of the tests when a test asks for one, because signals affect the whole process.
func TestMain(m *testing.M) {
	limit, err := time.ParseDuration(os.Getenv("LIFECYCLE_TEST_APP"))
	if err != nil {
		os.Exit(m.Run())
	}

	app := New(WithStopTimeout(NoLimit))
	app.OnStop("slow", func() {
		fmt.Println("stopping")
		time.Sleep(limit)
	})
	app.Service("web", func() { fmt.Println("ready") }, func() {})

	if err := app.Run(context.Background()); err != nil {
		os.Exit(1)
	}
}

func TestSignals(t *testing.T) {
	for name, test := range map[string]struct {
		stopTakes string
		signals   []syscall.Signal
		killedBy  syscall.Signal
	}{
		"one SIGTERM":   {"10ms", []syscall.Signal{syscall.SIGTERM}, 0},
		"one interrupt": {"10ms", []syscall.Signal{syscall.SIGINT}, 0},
		"second signal": {"10s", []syscall.Signal{syscall.SIGINT, syscall.SIGTERM}, syscall.SIGTERM},
	} {
		t.Run(
			name, func(t *testing.T) {
				t.Parallel()

				cmd := exec.CommandContext(t.Context(), os.Args[0]) //nolint:gosec // this test's own binary
				cmd.Env = append(os.Environ(), "LIFECYCLE_TEST_APP="+test.stopTakes)

				out, err := cmd.StdoutPipe()
				if err != nil {
					t.Fatal(err)
				}

				if err := cmd.Start(); err != nil {
					t.Fatal(err)
				}

				// The app prints a line when it's ready, and another when it's stopping.
				lines := bufio.NewScanner(out)
				for _, signal := range test.signals {
					lines.Scan()

					if err := cmd.Process.Signal(signal); err != nil {
						t.Fatal(err)
					}
				}

				for lines.Scan() {
					continue
				}

				err = cmd.Wait()
				if test.killedBy == 0 {
					if err != nil {
						t.Error(err)
					}

					return
				}

				exit, ok := errors.AsType[*exec.ExitError](err)
				if !ok {
					t.Fatalf("got %v, want an exit error", err)
				}

				if status, ok := exit.Sys().(syscall.WaitStatus); !ok || status.Signal() != test.killedBy {
					t.Errorf("got %v, want %v", exit, test.killedBy)
				}
			},
		)
	}
}
