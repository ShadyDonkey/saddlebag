# `saddlebag/logging`

Setting up `log/slog` from your app's config.

```shell
go get github.com/ShadyDonkey/saddlebag/logging
```

## Example usage

```toml
# config.toml
[log]
level = "debug"
format = "pretty"
```

```go
package main

import (
	"os"

	"github.com/ShadyDonkey/saddlebag/logging"
	"github.com/pelletier/go-toml/v2"
)

type Config struct {
	Log logging.Config `toml:"log"`
}

func main() {
	var cfg Config

	file, _ := os.ReadFile("config.toml")
	_ = toml.Unmarshal(file, &cfg)
	logger, _ := logging.New(os.Stderr, cfg.Log)

	// Optional
	// slog.SetDefault(logger)

	logger.Info("listening", "port", 8080)
}
```

You don't need a config file. You can also set it up in code:

```go
logger, _ := logging.New(os.Stderr, logging.Config{Level: logging.Debug, Format: logging.Pretty})
```

## Config

| Setting  | Values                           | Default |
|----------|----------------------------------|---------|
| `level`  | `debug`, `info`, `warn`, `error` | `info`  |
| `format` | `json`, `text`, `pretty`         | `json`  |

*Config uses tags that work with TOML, YAML, JSON, and environment variables.*

### Formats

| Format   | Best for                       | Example                                                     |
|----------|--------------------------------|-------------------------------------------------------------|
| `json`   | Production and log collectors  | `{"time":"…","level":"INFO","msg":"listening","port":8080}` |
| `text`   | Plain logs that are searchable | `time=… level=INFO msg=listening port=8080`                 |
| `pretty` | Development                    | `15:04:05 INF listening port=8080`                          |

`pretty` uses color in a terminal using [tint](https://github.com/lmittmann/tint). It turns color off for files and
pipes, or when `NO_COLOR` is set in accordance with [no-color.org](https://no-color.org/).

## Options

| Option                    | Use                                                       |
|---------------------------|-----------------------------------------------------------|
| `logging.WithSource`      | Adds the file and line that logged each message.          |
| `logging.WithReplaceAttr` | Renames, changes, or hides values before they're written. |

`WithReplaceAttr` only checks each attribute's own name. It can't see a password inside a struct that you log as one
value.