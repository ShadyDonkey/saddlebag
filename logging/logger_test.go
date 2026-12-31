package logging

import (
	"bytes"
	"encoding/json/v2"
	"log/slog"
	"strings"
	"testing"
)

func TestConfigLoads(t *testing.T) {
	var cfg Config
	if err := json.Unmarshal([]byte(`{"level":"warn","format":"pretty"}`), &cfg); err != nil {
		t.Fatal(err)
	}

	if want := (Config{Level: Warn, Format: Pretty}); cfg != want {
		t.Errorf("got %v, want %v", cfg, want)
	}

	if err := json.Unmarshal([]byte(`{"format":"prety"}`), &cfg); err == nil {
		t.Error("typo: no error")
	}
}

func TestFormats(t *testing.T) {
	for format, want := range map[Format]string{
		JSON:   `"level":"WARN","msg":"hello","id":1}`,
		Text:   "level=WARN msg=hello id=1",
		Pretty: "WRN hello id=1",
	} {
		var out bytes.Buffer

		logger := mustNew(t, &out, Config{Level: Warn, Format: format})
		logger.Info("hidden")
		logger.Warn("hello", "id", 1)

		if got := out.String(); !strings.HasSuffix(got, want+"\n") || strings.Contains(got, "hidden") {
			t.Errorf("format %s: got %q", format, got)
		}
	}
}

func TestEmptyConfig(t *testing.T) {
	var out bytes.Buffer

	logger := mustNew(t, &out, Config{})
	logger.Debug("hidden")
	logger.Info("shown")

	if got := out.String(); strings.Contains(got, "hidden") || !strings.Contains(got, `"msg":"shown"`) {
		t.Errorf("got %q", got)
	}
}

func TestOptionsWorkInEveryFormat(t *testing.T) {
	hidePassword := func(_ []string, attr slog.Attr) slog.Attr {
		if attr.Key == "password" {
			return slog.String(attr.Key, "[hidden]")
		}

		return attr
	}

	for format := range formats {
		var out bytes.Buffer

		logger := mustNew(t, &out, Config{Format: format}, WithSource(), WithReplaceAttr(hidePassword))
		logger.Info("hello", "password", "hunter2")

		got := out.String()
		if !strings.Contains(got, "logger_test.go") {
			t.Errorf("format %s: no source in %q", format, got)
		}

		if !strings.Contains(got, "[hidden]") || strings.Contains(got, "hunter2") {
			t.Errorf("format %s: password not hidden in %q", format, got)
		}
	}
}

func TestNewRejectsUnknownFormat(t *testing.T) {
	if _, err := New(&bytes.Buffer{}, Config{Format: 99}); err == nil {
		t.Error("no error")
	}
}

func mustNew(t *testing.T, out *bytes.Buffer, cfg Config, opts ...Option) *slog.Logger {
	t.Helper()

	logger, err := New(out, cfg, opts...)
	if err != nil {
		t.Fatal(err)
	}

	return logger
}
