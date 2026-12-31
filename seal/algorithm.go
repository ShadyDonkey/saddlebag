package seal

import (
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/sha256"
	"strconv"
)

// Algorithm is how a Box encrypts and decrypts values. Every app must choose one.
type Algorithm byte

const (
	// AES256GCM encrypts with AES-256 in GCM mode
	AES256GCM Algorithm = iota + 1
)

var algorithms = map[Algorithm]func(key []byte) (cipher.AEAD, error){
	AES256GCM: newAES256GCM,
}

func newCipher(algorithm Algorithm, key, purpose string, salt []byte) (cipher.AEAD, error) {
	info := "saddlebag/seal/" + strconv.Itoa(int(algorithm)) + "/" + purpose
	derived, err := hkdf.Key(sha256.New, []byte(key), salt, info, 32)
	if err != nil {
		return nil, err
	}

	return algorithms[algorithm](derived)
}
