package seal

import (
	"bytes"
	"encoding/hex"
	"errors"
	"strings"
	"testing"
)

const (
	keyA    = "test-only-key-do-not-use-anywhere-0"
	keyB    = "test-only-key-do-not-use-anywhere-1"
	purpose = "myapp/oauth-tokens"
	label   = "users.access_token:4"
	input   = "this is test input"
	salt    = "test-only-salt"

	sealedAESNoSalt = "015113bae9dfdf5eac50137e601bebe8f3bdbd92edd13c10669d2d2eb41ee1df7e13d0f74c585bc918c5b9daf44de4"
	sealedAESSalt   = "012d6b39ba34a8a04b866d9fcd1000fb46e63f12181ebfa224d5c2d9095a0a6e6249e4ca53c01d619840b85ee726e5"
)

func checkSamplesOpen(t *testing.T, samples map[Algorithm]string, opts ...Option) {
	t.Helper()

	for a := range algorithms {
		sample, ok := samples[a]
		if !ok {
			t.Errorf("format %d has no sample", a)

			continue
		}

		sealed, err := hex.DecodeString(sample)
		if err != nil {
			t.Fatal(err)
		}

		got, err := mustNew(t, a, purpose, []string{keyB, keyA}, opts...).Open(sealed, label)
		if err != nil || string(got) != input {
			t.Errorf("format %d: got %q, %v", a, got, err)
		}
	}
}

func mustNew(t testing.TB, algorithm Algorithm, boxPurpose string, keys []string, opts ...Option) *Box {
	t.Helper()

	box, err := New(algorithm, boxPurpose, keys, opts...)
	if err != nil {
		t.Fatal(err)
	}

	return box
}

func TestSealedNoSaltValuesOpen(t *testing.T) {
	checkSamplesOpen(
		t, map[Algorithm]string{
			AES256GCM: sealedAESNoSalt,
		},
	)
}

func TestSealedSaltValuesOpen(t *testing.T) {
	checkSamplesOpen(
		t, map[Algorithm]string{
			AES256GCM: sealedAESSalt,
		}, WithSalt(salt),
	)
}

func TestOpenRejects(t *testing.T) {
	box := mustNew(t, AES256GCM, purpose, []string{keyA})
	sealed := box.Seal([]byte(input), label)

	for name, other := range map[string]*Box{
		"key":     mustNew(t, AES256GCM, purpose, []string{keyB}),
		"purpose": mustNew(t, AES256GCM, "myapp/other", []string{keyA}),
		"salt":    mustNew(t, AES256GCM, purpose, []string{keyA}, WithSalt(salt)),
	} {
		if _, err := other.Open(sealed, label); !errors.Is(err, ErrOpen) {
			t.Errorf("different %s: got %v", name, err)
		}
	}

	if _, err := box.Open(sealed, "other label"); !errors.Is(err, ErrOpen) {
		t.Errorf("different label: got %v", err)
	}

	for i := range sealed {
		changed := bytes.Clone(sealed)
		changed[i] ^= 1

		if _, err := box.Open(changed, label); err == nil {
			t.Errorf("opened with byte %d changed", i)
		}
	}

	for _, bad := range [][]byte{nil, {0}, {255, 1, 2}} {
		if _, err := box.Open(bad, label); !errors.Is(err, ErrUnknownFormat) {
			t.Errorf("%v: got %v", bad, err)
		}
	}
}

func TestReseal(t *testing.T) {
	old := mustNew(t, AES256GCM, purpose, []string{keyA}).Seal([]byte(input), label)
	box := mustNew(t, AES256GCM, purpose, []string{keyB, keyA})

	fresh, resealed, err := box.Reseal(old, label)
	if err != nil || !resealed {
		t.Fatalf("old key: resealed is %t, error is %v", resealed, err)
	}

	got, err := mustNew(t, AES256GCM, purpose, []string{keyB}).Open(fresh, label)
	if err != nil || string(got) != input {
		t.Errorf("open with new key only: got %q, %v", got, err)
	}

	same, resealed, err := box.Reseal(fresh, label)
	if err != nil || resealed || !bytes.Equal(same, fresh) {
		t.Errorf("up to date: got %q, resealed is %t, error is %v", same, resealed, err)
	}

	if _, _, err := box.Reseal(old, "other label"); !errors.Is(err, ErrOpen) {
		t.Errorf("different label: got %v", err)
	}
}

func TestNewRejects(t *testing.T) {
	good := []string{keyA}

	for name, create := range map[string]func() (*Box, error){
		"unknown algorithm": func() (*Box, error) {
			return New(0, purpose, good)
		},
		"no purpose": func() (*Box, error) {
			return New(AES256GCM, "", good)
		},
		"no keys": func() (*Box, error) {
			return New(AES256GCM, purpose, nil)
		},
		"empty salt": func() (*Box, error) {
			return New(AES256GCM, purpose, good, WithSalt(""))
		},
		"short second key": func() (*Box, error) {
			return New(AES256GCM, purpose, []string{keyA, strings.Repeat("x", MinKeyLength-1)})
		},
	} {
		if _, err := create(); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func FuzzOpen(f *testing.F) {
	box := mustNew(f, AES256GCM, purpose, []string{keyA})

	f.Add([]byte{})
	f.Add([]byte{byte(AES256GCM), 0})
	f.Add(box.Seal([]byte(input), "another label"))

	f.Fuzz(
		func(t *testing.T, sealed []byte) {
			if _, err := box.Open(sealed, label); err == nil {
				t.Error("opened a value that was never sealed")
			}
		},
	)
}
