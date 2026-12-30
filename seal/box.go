package seal

import (
	"crypto/cipher"
	"errors"
	"fmt"
)

// MinKeyLength is the shortest key New accepts, in bytes.
const MinKeyLength = 32

var (
	// ErrOpen means the value was changed, or was sealed with a different key, salt, purpose, or label.
	ErrOpen = errors.New("seal: failed to open value")
	// ErrUnknownFormat means the value is empty or its first byte isn't a known format.
	ErrUnknownFormat = errors.New("seal: unknown format")
)

// Box seals and opens values bound to a single purpose.
type Box struct {
	algorithm Algorithm
	ciphers   map[Algorithm][]cipher.AEAD
}

// New returns a Box that seals with the algorithm and the first key provided.
//
// Any other keys provided are alternative keys for opening and resealing.
// Purpose gives each use of the same key its own variation. Purpose can be anything, but recommended to be project name
// and use, such as "myapp/oauth-tokens".
// Once purpose is set do not change it, values sealed are bound to the purpose.
func New(algorithm Algorithm, purpose string, keys []string, opts ...Option) (*Box, error) {
	if _, ok := algorithms[algorithm]; !ok {
		return nil, fmt.Errorf("seal: unknown algorithm: %d", algorithm)
	}

	if purpose == "" {
		return nil, errors.New("seal: no purpose provided")
	}

	if len(keys) == 0 {
		return nil, errors.New("seal: no keys provided")
	}

	var o options

	for _, opt := range opts {
		if err := opt(&o); err != nil {
			return nil, err
		}
	}

	box := &Box{
		algorithm: algorithm,
		ciphers:   make(map[Algorithm][]cipher.AEAD, len(algorithms)),
	}

	for i, key := range keys {
		if len(key) < MinKeyLength {
			return nil, fmt.Errorf(
				"seal: key %d of %d is shorter than %d bytes",
				i+1,
				len(keys),
				MinKeyLength,
			)
		}

		for a := range algorithms {
			aead, err := newCipher(a, key, purpose, o.salt)
			if err != nil {
				return nil, fmt.Errorf("seal: key %d of %d: %w", i+1, len(keys), err)
			}

			box.ciphers[a] = append(box.ciphers[a], aead)
		}
	}

	return box, nil
}

// Seal encrypts the input with the Box's active algorithm and binds it to the label.
// Returns the resulting ciphertext.
func (b *Box) Seal(input []byte, label string) []byte {
	aead := b.ciphers[b.algorithm][0]

	sealed := make([]byte, 1, 1+len(input)+aead.Overhead())
	sealed[0] = byte(b.algorithm)

	//nolint:gosec // underlying cipher makes its own nonce
	return aead.Seal(
		sealed,
		nil,
		input,
		[]byte(label),
	)
}

// Open decrypts a sealed value that is bound to the label.
func (b *Box) Open(sealed []byte, label string) ([]byte, error) {
	out, _, err := b.open(sealed, []byte(label))

	return out, err
}

// Reseal re-encrypts a sealed value if it doesn't use the Box's algorithm and first key. Use it to replace an old key
// or move to a new algorithm.
//
// If resealed is true, save output in place of the old value, but only if the stored value hasn't changed since you
// read it. If resealed is false, output is the sealed value you passed in.
func (b *Box) Reseal(sealed []byte, label string) (output []byte, resealed bool, err error) {
	out, key, err := b.open(sealed, []byte(label))
	if err != nil {
		return nil, false, err
	}

	if key == 0 && Algorithm(sealed[0]) == b.algorithm {
		return sealed, false, nil
	}

	return b.Seal(out, label), true, nil
}

func (b *Box) open(sealed, label []byte) (output []byte, key int, err error) {
	if len(sealed) == 0 {
		return nil, 0, ErrUnknownFormat
	}

	aeads, ok := b.ciphers[Algorithm(sealed[0])]

	if !ok {
		return nil, 0, ErrUnknownFormat
	}

	for i, aead := range aeads {
		opened, openErr := aead.Open(nil, nil, sealed[1:], label)

		if openErr == nil {
			return opened, i, nil
		}
	}

	return nil, 0, ErrOpen
}
