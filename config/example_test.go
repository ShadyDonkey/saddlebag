package config_test

import (
	"log/slog"
	"time"

	"github.com/ShadyDonkey/saddlebag/config"
)

type Config struct {
	Token config.Secret `toml:"token"`
	Web   Web           `toml:"web"`
}

type Web struct {
	Host      string          `toml:"host"`
	Port      config.Env[int] `toml:"port"       config:"default=8080"`
	Timeout   config.Duration `toml:"timeout"    config:"default=30s"`
	MaxUpload config.ByteSize `toml:"max_upload" config:"optional"`
}

func (w Web) Validate() error {
	return config.Join(
		config.Check(w.Port.Get() <= 65535, "port", "must be 65535 or less"),
		config.Check(w.Timeout.Get() >= time.Second, "timeout", "must be 1s or more"),
	)
}

func Example() {
	// Set a default in code when a tag can't hold it.
	cfg := Config{Web: Web{MaxUpload: 10 * config.MB}}

	if err := config.Load("config.toml", &cfg); err != nil {
		slog.Error("could not load the config", "error", err)

		return
	}

	slog.Info("loaded the config", "host", cfg.Web.Host, "port", cfg.Web.Port, "token", cfg.Token) // token=[redacted]
}
