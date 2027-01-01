package apikey

import (
	"bytes"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"
)

const sample = "myapp_FQLArQCw_Ni8610e2FDaSVsSfjmZVUIsLyLa1m2EX0IySPp"

func mustNew(t *testing.T, prefix string, opts ...Option) *Keys {
	t.Helper()

	keys, err := New(prefix, opts...)
	if err != nil {
		t.Fatal(err)
	}

	return keys
}

func TestSampleIsRecognized(t *testing.T) {
	if _, err := mustNew(t, "myapp").Hash(sample); err != nil {
		t.Error(err)
	}
}

func TestCreate(t *testing.T) {
	keys := mustNew(t, "myapp_live")
	key := keys.Create()

	want := len("myapp_live__") + defaultIDLength + defaultSecretLength + checkCodeLength
	if len(key.Text) != want {
		t.Errorf("got %d characters, want %d", len(key.Text), want)
	}

	if !strings.HasPrefix(key.Text, "myapp_live_"+key.ID+"_") {
		t.Errorf("%q doesn't start with its prefix and ID", key.Text)
	}

	if got, err := keys.Hash(key.Text); err != nil || !bytes.Equal(got, key.Hash) {
		t.Errorf("got %x, %v, want %x", got, err, key.Hash)
	}

	if other := keys.Create(); other.Text == key.Text || other.ID == key.ID {
		t.Error("two keys are the same")
	}
}

func TestChangedLengthsKeepOldKeys(t *testing.T) {
	before := mustNew(t, "myapp")
	after := mustNew(t, "myapp", WithIDLength(MinIDLength), WithSecretLength(60))

	if _, err := after.Hash(before.Create().Text); err != nil {
		t.Errorf("key from before: %v", err)
	}

	if _, err := before.Hash(after.Create().Text); err != nil {
		t.Errorf("key from after: %v", err)
	}
}

func TestHashRejects(t *testing.T) {
	keys := mustNew(t, "myapp")

	for i := range sample {
		changed := []byte(sample)
		if changed[i] == 'x' {
			changed[i] = 'y'
		} else {
			changed[i] = 'x'
		}

		if _, err := keys.Hash(string(changed)); !errors.Is(err, ErrInvalidKey) {
			t.Errorf("character %d changed: got %v", i, err)
		}
	}

	short := "myapp_abcdefgh_tooshort"

	for name, text := range map[string]string{
		"empty":        "",
		"prefix only":  "myapp_",
		"cut off":      sample[:len(sample)-1],
		"extra text":   sample + "0",
		"short secret": short + checkCode(short),
		"other kind":   mustNew(t, "myapp_live").Create().Text,
	} {
		if _, err := keys.Hash(text); !errors.Is(err, ErrInvalidKey) {
			t.Errorf("%s: got %v", name, err)
		}
	}
}

func TestPrintingHidesTheSecret(t *testing.T) {
	key := mustNew(t, "myapp").Create()

	var out bytes.Buffer

	slog.New(slog.NewJSONHandler(&out, nil)).Info("created", "key", key)
	slog.New(slog.NewJSONHandler(&out, nil)).Info("created", "inside", struct{ Key Key }{key})
	fmt.Fprintf(&out, "%v %+v %s", key, key, key)

	if got := out.String(); strings.Contains(got, key.Text) || !strings.Contains(got, key.ID) {
		t.Errorf("got %q", got)
	}
}

func TestNewRejects(t *testing.T) {
	for _, prefix := range []string{
		"", "MyApp", "my-app", "my app", "_myapp", "myapp_", "my__app", "1app", strings.Repeat("a", 33),
	} {
		if _, err := New(prefix); err == nil {
			t.Errorf("prefix %q: no error", prefix)
		}
	}

	for name, opt := range map[string]Option{
		"short ID":     WithIDLength(MinIDLength - 1),
		"long ID":      WithIDLength(maxIDLength + 1),
		"short secret": WithSecretLength(MinSecretLength - 1),
		"long secret":  WithSecretLength(maxSecretLength + 1),
	} {
		if _, err := New("myapp", opt); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}
