package seal

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/sha256"
	"strconv"
)

type Algorithm byte

const (
	AES256GCM Algorithm = iota + 1
)

var algorithms = map[Algorithm]func(key []byte) (cipher.AEAD, error){
	AES256GCM: newAES256GCM,
}

func newAES256GCM(key []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(key)

	if err != nil {
		return nil, err
	}

	return cipher.NewGCMWithRandomNonce(block)
}

func newCipher(algorithm Algorithm, key, purpose string) (cipher.AEAD, error) {
	salt := "saddlebag/seal/" + strconv.Itoa(int(algorithm))

	derived, err := hkdf.Key(sha256.New, []byte(key), []byte(salt), purpose, 32)

	if err != nil {
		return nil, err
	}

	return algorithms[algorithm](derived)
}
