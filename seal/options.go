package seal

import (
	"errors"
)

// Option changes how New sets up a Box.
type Option func(*options) error

type options struct {
	salt []byte
}

// WithSalt mixes the given salt into every encryption key. It is recommended if you want an extra layer of security.
// It is recommended to store salt apart from the keys.
//
// Once values are sealed, do not add, change, or remove the salt. They won't open.
func WithSalt(salt string) Option {
	return func(o *options) error {
		if salt == "" {
			return errors.New("seal: salt is empty")
		}

		o.salt = []byte(salt)

		return nil
	}
}
