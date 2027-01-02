package apikey

import (
	"crypto/hkdf"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/binary"
)

const signingPurpose = "saddlebag/apikey/signing"

// codeFunc makes the check code for the rest of a key's text.
type codeFunc func(text string) string

func newSignedCode(secret string) (codeFunc, error) {
	key, err := hkdf.Key(sha256.New, []byte(secret), nil, signingPurpose, sha256.Size)
	if err != nil {
		return nil, err
	}

	return func(text string) string {
		mac := hmac.New(sha256.New, key)
		_, _ = mac.Write([]byte(text))

		return encodeCode(binary.BigEndian.Uint64(mac.Sum(nil)))
	}, nil
}
