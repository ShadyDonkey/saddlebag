package seal

import (
	"crypto/cipher"
	"errors"
	"fmt"
)

const MinKeyLength = 32

var (
	ErrOpen          = errors.New("seal: cannot open value")
	ErrUnknownFormat = errors.New("seal: unknown format")
)

type Box struct {
	algorithm Algorithm
	ciphers   map[Algorithm][]cipher.AEAD
}

func New(algorithm Algorithm, purpose string, keys []string) (*Box, error) {
	if _, ok := algorithms[algorithm]; !ok {
		return nil, fmt.Errorf("seal: unknown algorithm: %d", algorithm)
	}

	if purpose == "" {
		return nil, fmt.Errorf("seal: empty purpose is not allowed")
	}

	if len(keys) == 0 {
		return nil, fmt.Errorf("seal: empty keys is not allowed")
	}

	box := &Box{
		algorithm: algorithm,
		ciphers:   make(map[Algorithm][]cipher.AEAD, len(algorithms)),
	}

	for i, key := range keys {
		if len(key) < MinKeyLength {
			return nil, fmt.Errorf("seal: key %d of %d is shorter than %d bytes", i+1, len(key), MinKeyLength)
		}

		for a := range algorithms {
			aead, err := newCipher(a, key, purpose)

			if err != nil {
				return nil, fmt.Errorf("seal: key %d of %d: %w", i+1, len(keys), err)
			}

			box.ciphers[a] = append(box.ciphers[a], aead)
		}
	}

	return box, nil
}

func (b *Box) Seal(plaintext []byte, label string) []byte {
	aead := b.ciphers[b.algorithm][0]
	sealed := make([]byte, 1, 1+len(plaintext)+aead.Overhead())
	sealed[0] = byte(b.algorithm)

	return aead.Seal(sealed, nil, plaintext, []byte(label))
}

func (b *Box) Open(sealed []byte, label string) ([]byte, error) {
	plaintext, _, err := b.open(sealed, label)

	return plaintext, err
}

func (b *Box) Reseal(sealed []byte, label string) (updated []byte, changed bool, err error) {
	plaintext, key, err := b.open(sealed, label)

	if err != nil {
		return nil, false, err
	}

	if key == 0 && Algorithm(sealed[0]) == b.algorithm {
		return sealed, false, nil
	}

	return b.Seal(plaintext, label), true, nil
}

func (b *Box) open(sealed []byte, label string) (plaintext []byte, key int, err error) {
	if len(sealed) == 0 {
		return nil, 0, ErrUnknownFormat
	}

	aeads, ok := b.ciphers[Algorithm(sealed[0])]

	if !ok {
		return nil, 0, ErrUnknownFormat
	}

	for i, aead := range aeads {
		opened, openErr := aead.Open(nil, nil, sealed[1:], []byte(label))

		if openErr == nil {
			return opened, i, nil
		}
	}

	return nil, 0, ErrOpen
}
