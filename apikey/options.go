package apikey

import (
	"fmt"
	"net/http"
)

const (
	// MinIDLength is the minimum allowed length for a key ID.
	MinIDLength     = 6

	// MinSecretLength is the minimum allowed length for a secret.
	MinSecretLength = 32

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
