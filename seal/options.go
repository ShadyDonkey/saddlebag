package seal

import (
	"errors"
)

type Option func(*options) error

type options struct {
	salt []byte
}

func WithSalt(salt string) Option {
	return func(o *options) error {
		if salt == "" {
			return errors.New("seal: salt is empty")
		}

		o.salt = []byte(salt)

		return nil
	}
}
