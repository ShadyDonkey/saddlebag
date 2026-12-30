package seal

import (
	"encoding/hex"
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
