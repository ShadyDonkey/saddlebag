package apikey

import (
	"errors"
	"fmt"
	"net/http"
)

const (
	// MinIDLength is the minimum allowed length for a key ID.
	MinIDLength = 6

	// MinSecretLength is the minimum allowed length for a secret.
	MinSecretLength = 32

	// MinSigningSecretLength is the minimum allowed length for a signing secret, in bytes.
	MinSigningSecretLength = 32

	defaultIDLength     = 8
	defaultSecretLength = 32
	maxIDLength         = 64
	maxSecretLength     = 256
)

// Option is a functional option that configures Keys.
// It modifies Keys and returns an error if the configuration is invalid.
type Option func(*Keys) error

// WithIDLength returns an Option that sets the length of the key ID.
// The length must be between MinIDLength and maxIDLength inclusive; otherwise, an error is returned.
func WithIDLength(length int) Option {
	return func(k *Keys) error {
		if length < MinIDLength || length > maxIDLength {
			return fmt.Errorf("apikey: ID length of %d is not between %d and %d", length, MinIDLength, maxIDLength)
		}

		k.idLength = length

		return nil
	}
}

// WithSecretLength returns an Option that sets the secret length for generated keys.
// It returns an error if the length is outside the range from MinSecretLength to 256.
func WithSecretLength(length int) Option {
	return func(k *Keys) error {
		if length < MinSecretLength || length > maxSecretLength {
			return fmt.Errorf(
				"apikey: secret length of %d is not between %d and %d", length, MinSecretLength, maxSecretLength,
			)
		}

		k.secretLength = length

		return nil
	}
}

// WithSigningSecrets returns an Option that signs each key's check code, so made-up keys are rejected before the
// lookup. The first secret signs new keys, and keys signed with any of them are accepted. Keep an old secret in the
// list until every key signed with it has been replaced.
//
// Keys that aren't signed are rejected unless you also use WithMixedKeys.
// It returns an error if there are no secrets or one is shorter than MinSigningSecretLength.
func WithSigningSecrets(secrets []string) Option {
	return func(k *Keys) error {
		if len(secrets) == 0 {
			return errors.New("apikey: no signing secrets provided")
		}

		codes := make([]codeFunc, 0, len(secrets))

		for i, secret := range secrets {
			if len(secret) < MinSigningSecretLength {
				return fmt.Errorf(
					"apikey: signing secret %d of %d is shorter than %d bytes",
					i+1,
					len(secrets),
					MinSigningSecretLength,
				)
			}

			code, err := newSignedCode(secret)
			if err != nil {
				return fmt.Errorf("apikey: signing secret %d of %d: %w", i+1, len(secrets), err)
			}

			codes = append(codes, code)
		}

		k.codes = codes
		k.signed = true

		return nil
	}
}

// WithMixedKeys returns an Option that accepts unsigned keys, and keys signed with a secret you no longer have,
// alongside signed ones. Use it with WithSigningSecrets while you replace those keys, then remove it.
//
// Until you remove it, check codes aren't checked, so made-up and mistyped keys reach your lookup.
func WithMixedKeys() Option {
	return func(k *Keys) error {
		k.mixed = true

		return nil
	}
}

// RequireOption changes how Require answers requests.
type RequireOption func(*requireOptions)

type requireOptions struct {
	onError func(w http.ResponseWriter, r *http.Request, err error)
}

// WithErrorHandler replaces the default answers for requests that fail the check. The error is ErrInvalidKey for a bad
// key, or whatever your Lookup returned.
func WithErrorHandler(handler func(w http.ResponseWriter, r *http.Request, err error)) RequireOption {
	return func(o *requireOptions) {
		o.onError = handler
	}
}
