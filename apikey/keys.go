package apikey

import (
	"errors"
	"fmt"
	"regexp"
)

const (
	alphabet        = "0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ"
	checkCodeLength = 6
	maxPrefixLength = 32
)

var (
	// ErrInvalidKey means the key is missing, mistyped, or not one the app accepts.
	ErrInvalidKey = errors.New("apikey: invalid key")

	validPrefix = regexp.MustCompile(`^[a-z][a-z0-9]*(_[a-z0-9]+)*$`)
)

// Keys creates and recognizes one kind of key
type Keys struct {
	prefix       string
	idLength     int
	secretLength int
}

type Key struct {
	ID   string
	Text string
	Hash []byte
}

// New creates a Keys instance with the given prefix (such as "myapp" or "myapp_live") and applies the given options.
// Prefix must be at most 32 characters and match ^[a-z][a-z0-9]*(_[a-z0-9]+)*$.
// It returns an error if the prefix is invalid or any option returns an error.
func New(prefix string, opts ...Option) (*Keys, error) {
	if len(prefix) > maxPrefixLength || !validPrefix.MatchString(prefix) {
		return nil, fmt.Errorf("apikey: invalid prefix: %s", prefix)
	}

	keys := &Keys{
		prefix:       prefix,
		idLength:     defaultIDLength,
		secretLength: defaultSecretLength,
	}

	for _, opt := range opts {
		if err := opt(keys); err != nil {
			return nil, err
		}
	}

	return keys, nil
}
