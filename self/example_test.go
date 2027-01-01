package self_test

import (
	"context"
	"log/slog"

	"github.com/ShadyDonkey/saddlebag/self"
)

func Example() {
	slog.Info("starting", "version", self.Version(), "commit", self.Commit(), "channel", self.Channel())

	latest, err := self.Latest(context.Background(), "ShadyDonkey/myapp")
	if err != nil {
		slog.Warn("could not check for updates", "error", err)

		return
	}

	if latest.NewerThan(self.Version()) {
		slog.Info("a newer version is available", "version", latest.Version, "url", latest.URL)
	}
}
