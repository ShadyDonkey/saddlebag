package lifecycle_test

import (
	"context"
	"database/sql"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/ShadyDonkey/saddlebag/lifecycle"
)

func Example() {
	app := lifecycle.New(lifecycle.WithLogger(slog.Default()))
	defer app.CleanupIfNotRun()

	db, err := sql.Open("postgres", os.Getenv("DATABASE_URL"))
	if err != nil {
		slog.Error("could not open the database", "error", err)

		return
	}

	// Add parts in the order they're needed. The web server stops first, then the database closes.
	app.OnStop("database", db.Close)
	app.Go("web", serve)

	if err := app.Run(context.Background()); err != nil {
		slog.Error("app stopped", "error", err)
	}
}

// serve runs a web server until ctx ends, then waits for current requests to finish.
func serve(ctx context.Context) error {
	server := &http.Server{Addr: ":8080", ReadHeaderTimeout: 5 * time.Second}
	failed := make(chan error, 1)

	go func() { failed <- server.ListenAndServe() }()

	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
		return server.Shutdown(context.WithoutCancel(ctx))
	}
}
