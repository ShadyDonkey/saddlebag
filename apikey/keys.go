package apikey

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"hash/crc32"
	"log/slog"
	"regexp"
	"strings"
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

type (
	// Keys creates and recognizes one kind of key
	Keys struct {
		prefix       string
		idLength     int
		secretLength int
		codes        []codeFunc
		signed       bool
		mixed        bool
	}

	// Key is a generated credential holding its public identifier, complete text, and hash for storage and verification.
	Key struct {
		// ID is the public identifier of the key.
		ID string

		// Text is the complete plaintext key with prefix, identifier, secret, and check code.
		Text string `json:"-"`

		// Hash is the SHA-256 hash of Text for storage and verification.
		Hash []byte `json:"-"`
	}
)

func (k Key) String() string {
	return k.ID
}

// LogValue returns the key's public identifier as a log value, avoiding exposure of its text and hash.
func (k Key) LogValue() slog.Value {
	return slog.StringValue(k.ID)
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
		codes:        []codeFunc{checkCode},
	}

	for _, opt := range opts {
		if err := opt(keys); err != nil {
			return nil, err
		}
	}

	if keys.mixed && !keys.signed {
		return nil, errors.New("apikey: WithMixedKeys needs WithSigningSecrets")
	}

	return keys, nil
}

// Create returns a new Key with a random ID and secret, prefix, check code, and SHA-256 hash of its text.
// With WithSigningSecrets, the check code is signed with the first secret.
func (k *Keys) Create() Key {
	id := randomText(k.idLength)
	text := k.prefix + "_" + id + "_" + randomText(k.secretLength)
	text += k.codes[0](text)

	return Key{
		ID:   id,
		Text: text,
		Hash: hash(text),
	}
}

// Hash validates text as a key created by Keys and returns its SHA-256 hash.
// It returns ErrInvalidKey if the prefix, ID, secret, check code, lengths, or characters are invalid.
// With WithMixedKeys, the check code can be anything of the right length and characters.
func (k *Keys) Hash(text string) ([]byte, error) {
	rest, ok := strings.CutPrefix(text, k.prefix+"_")
	if !ok {
		return nil, ErrInvalidKey
	}

	id, secret, ok := strings.Cut(rest, "_")
	if !ok || !isPart(id, MinIDLength, maxIDLength) ||
		!isPart(secret, MinSecretLength+checkCodeLength, maxSecretLength+checkCodeLength) {
		return nil, ErrInvalidKey
	}

	split := len(text) - checkCodeLength
	if !k.mixed && !k.isCode(text[:split], text[split:]) {
		return nil, ErrInvalidKey
	}

	return hash(text), nil
}

func (k *Keys) isCode(text, code string) bool {
	for _, makeCode := range k.codes {
		if hmac.Equal([]byte(makeCode(text)), []byte(code)) {
			return true
		}
	}

	return false
}

func hash(text string) []byte {
	sum := sha256.Sum256([]byte(text))

	return sum[:]
}

func isPart(text string, shortest, longest int) bool {
	return len(text) >= shortest && len(text) <= longest && strings.Trim(text, alphabet) == ""
}

func checkCode(text string) string {
	return encodeCode(uint64(crc32.ChecksumIEEE([]byte(text))))
}

func encodeCode(sum uint64) string {
	code := make([]byte, checkCodeLength)

	for i := range code {
		code[checkCodeLength-1-i] = alphabet[sum%uint64(len(alphabet))]
		sum /= uint64(len(alphabet))
	}

	return string(code)
}

func randomText(length int) string {
	const limit = 256 - 256%len(alphabet)

	text := make([]byte, 0, length)
	random := make([]byte, length)

	for len(text) < length {
		_, _ = rand.Read(random)

		for _, b := range random {
			if int(b) < limit && len(text) < length {
				text = append(text, alphabet[int(b)%len(alphabet)])
			}
		}
	}

	return string(text)
}
