package config

import (
	"bytes"
	"encoding/json/v2"
	"fmt"
	"log/slog"
	"strings"
	"testing"
	"time"
)

type settings struct {
	Token   Secret   `json:"token"`
	Keys    Secrets  `json:"keys"`
	Port    Env[int] `json:"port"`
	Timeout Duration `json:"timeout"`
	Size    ByteSize `json:"size"`
	hidden  Secret
	hiddens Secrets
}

func TestPrinting(t *testing.T) {
	secret := NewSecret("hunter2")
	keys := Secrets{secret, secret}
	s := settings{secret, keys, Value(8080), Duration(time.Hour), 10 * MB, secret, keys}

	text, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}

	want := `{"token":"[redacted]","keys":["[redacted]","[redacted]"],"port":8080,"timeout":"1h0m0s","size":"10MB"}`
	if string(text) != want {
		t.Errorf("got %s, want %s", text, want)
	}

	var out bytes.Buffer

	for _, handler := range []slog.Handler{slog.NewJSONHandler(&out, nil), slog.NewTextHandler(&out, nil)} {
		slog.New(handler).
			Info("m", "all", s, "pointer", &s, "token", s.Token, "keys", s.Keys, "port", s.Port, "timeout", s.Timeout)
	}

	for _, verb := range []string{"%v", "%+v", "%#v", "%s", "%q", "%x", "%d"} {
		fmt.Fprintf(&out, verb+verb+verb+verb, s, &s, s.Token, s.Keys)
	}

	if strings.Contains(out.String(), "hunter2") || strings.Contains(out.String(), fmt.Sprintf("%x", "hunter2")) {
		t.Errorf("the secret is in %s", &out)
	}

	if !strings.Contains(out.String(), `"port":8080,"timeout":"1h0m0s"`) {
		t.Errorf("unreadable values in %s", &out)
	}
}

func TestByteSize(t *testing.T) {
	for text, want := range map[string]ByteSize{
		"0": 0, "1024": 1024, "1KB": 1000, "1KiB": 1024, "10 mb": 10_000_000, "2GiB": 2 << 30, "5B": 5, "1tib": 1 << 40,
		"1.5GB": 1_500_000_000, "0.5KiB": 512,
	} {
		var got ByteSize
		if err := got.UnmarshalText([]byte(text)); err != nil || got != want {
			t.Errorf("%s: got %d, %v", text, got, err)
		}

		var again ByteSize
		if err := again.UnmarshalText([]byte(got.String())); err != nil || again != got {
			t.Errorf("%s: %s reads as %d, %v", text, got, again, err)
		}
	}

	for _, text := range []string{
		"", "MB", "-1", "1,5GB", "1.5", "1.0001KB", "1/2MB", "1e3", "10XB", "9999999TB", "9223372036854775808",
	} {
		if err := new(ByteSize).UnmarshalText([]byte(text)); err == nil {
			t.Errorf("%q: no error", text)
		}
	}
}

func TestRequired(t *testing.T) {
	for name, value := range map[string]any{
		"text": "", "secret": Secret{}, "env": Env[int]{}, "list": []string{}, "secrets": Secrets{}, "nil": nil,
	} {
		if err := Required(name, value); err == nil || err.Error() != name+": required" {
			t.Errorf("%s: got %v", name, err)
		}
	}

	if err := Join(Required("secret", NewSecret("x")), Required("env", Value(0)), Field("other", nil)); err != nil {
		t.Errorf("got %v", err)
	}
}
