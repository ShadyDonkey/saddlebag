package logging_test

import (
	"log/slog"
	"os"

	"github.com/ShadyDonkey/saddlebag/logging"
)

func Example() {
	cfg := logging.Config{
		Level:  logging.Debug,
		Format: logging.Text,
	}

	noTime := logging.WithReplaceAttr(
		func(_ []string, attr slog.Attr) slog.Attr {
			if attr.Key == slog.TimeKey {
				return slog.Attr{}
			}

			return attr
		},
	)

	logger, err := logging.New(os.Stdout, cfg, noTime)
	if err != nil {
		panic(err)
	}

	logger.Debug("listening", "port", 8080)

	// Output:
	// level=DEBUG msg=listening port=8080
}
