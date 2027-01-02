package apikey

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
)

const (
	firstSecret  = "only-for-tests-signing-secret-001"
	secondSecret = "only-for-tests-signing-secret-002"

	// signedSample is sample, signed with firstSecret.
	signedSample = "myapp_FQLArQCw_Ni8610e2FDaSVsSfjmZVUIsLyLa1m2EXOeaBPN"
)

func signedWith(secrets ...string) Option {
	return WithSigningSecrets(secrets)
}

func TestSignedSampleIsRecognized(t *testing.T) {
	if _, err := mustNew(t, "myapp", signedWith(firstSecret)).Hash(signedSample); err != nil {
		t.Error(err)
	}
}

func TestSignedKeys(t *testing.T) {
	signed := mustNew(t, "myapp", signedWith(firstSecret))
	other := mustNew(t, "myapp", signedWith(secondSecret))
	rotated := mustNew(t, "myapp", signedWith(secondSecret, firstSecret))
	mixed := mustNew(t, "myapp", WithMixedKeys(), signedWith(firstSecret))
	unsigned := mustNew(t, "myapp")

	for name, test := range map[string]struct {
		from, to *Keys
		accepted bool
	}{
		"same secret":                 {signed, signed, true},
		"different secret":            {signed, other, false},
		"unsigned":                    {unsigned, signed, false},
		"signing turned off":          {signed, unsigned, false},
		"old secret still listed":     {signed, rotated, true},
		"new keys use the new secret": {rotated, other, true},
		"old secret isn't used":       {rotated, signed, false},
		"mixed with signed":           {signed, mixed, true},
		"mixed with unsigned":         {unsigned, mixed, true},
		"mixed with a lost secret":    {other, mixed, true},
		"mixed still signs":           {mixed, signed, true},
	} {
		_, err := test.to.Hash(test.from.Create().Text)
		if test.accepted && err != nil || !test.accepted && !errors.Is(err, ErrInvalidKey) {
			t.Errorf("%s: got %v", name, err)
		}
	}
}

func TestSignedHashRejectsChanges(t *testing.T) {
	keys := mustNew(t, "myapp", signedWith(firstSecret))

	for i := range signedSample {
		changed := []byte(signedSample)
		if changed[i] == 'x' {
			changed[i] = 'y'
		} else {
			changed[i] = 'x'
		}

		if _, err := keys.Hash(string(changed)); !errors.Is(err, ErrInvalidKey) {
			t.Errorf("character %d changed: got %v", i, err)
		}
	}
}

func TestMixedKeysRejectsMalformed(t *testing.T) {
	keys := mustNew(t, "myapp", signedWith(firstSecret), WithMixedKeys())

	for name, text := range map[string]string{
		"empty":         "",
		"short secret":  "myapp_abcdefgh_tooshort",
		"bad character": sample[:len(sample)-1] + "!",
		"other kind":    mustNew(t, "myapp_live").Create().Text,
	} {
		if _, err := keys.Hash(text); !errors.Is(err, ErrInvalidKey) {
			t.Errorf("%s: got %v", name, err)
		}
	}
}

func TestUnsignedKeySkipsLookup(t *testing.T) {
	lookup := func(context.Context, []byte) (caller, error) {
		t.Error("lookup was called")

		return caller{}, nil
	}

	keys := mustNew(t, "myapp", signedWith(firstSecret))

	w := send(Require(keys, lookup)(http.NotFoundHandler()), "Bearer "+sample)
	if w.Code != http.StatusUnauthorized {
		t.Errorf("got %d", w.Code)
	}
}

func TestSigningRejectsBadSettings(t *testing.T) {
	short := firstSecret[:MinSigningSecretLength-1]

	for name, opt := range map[string]Option{
		"nil list":         WithSigningSecrets(nil),
		"empty list":       WithSigningSecrets([]string{}),
		"empty secret":     signedWith(""),
		"short secret":     signedWith(short),
		"short old secret": signedWith(firstSecret, short),
		"mixed on its own": WithMixedKeys(),
	} {
		_, err := New("myapp", opt)
		if err == nil {
			t.Errorf("%s: no error", name)
		} else if strings.Contains(err.Error(), short) {
			t.Errorf("%s: error shows the secret: %v", name, err)
		}
	}
}
