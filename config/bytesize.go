package config

import (
	"math/big"
	"strconv"
	"strings"
)

// ByteSize is a number of bytes, such as "10MB" or "512KiB".
type ByteSize int64

// These are the units ByteSize reads. 1 KB is 1,000 bytes and 1 KiB is 1,024.
const (
	KB ByteSize = 1000
	MB ByteSize = 1000 * KB
	GB ByteSize = 1000 * MB
	TB ByteSize = 1000 * GB

	KiB ByteSize = 1024
	MiB ByteSize = 1024 * KiB
	GiB ByteSize = 1024 * MiB
	TiB ByteSize = 1024 * GiB
)

var byteUnits = []struct {
	name string
	size ByteSize
}{
	{"TiB", TiB},
	{"TB", TB},
	{"GiB", GiB},
	{"GB", GB},
	{"MiB", MiB},
	{"MB", MB},
	{"KiB", KiB},
	{"KB", KB},
	{"B", 1},
}

// Get returns the number of bytes.
func (b ByteSize) Get() int64 {
	return int64(b)
}

// String returns the exact size in the largest unit that fits, such as "10MB".
func (b ByteSize) String() string {
	for _, unit := range byteUnits {
		if b != 0 && b%unit.size == 0 {
			return strconv.FormatInt(int64(b/unit.size), 10) + unit.name
		}
	}

	return "0B"
}

// MarshalText returns the same text as String.
func (b ByteSize) MarshalText() ([]byte, error) {
	return []byte(b.String()), nil
}

// UnmarshalText reads a number with an optional unit in any case, such as 1.5GB. Without a unit, it's in bytes.
func (b *ByteSize) UnmarshalText(text []byte) error {
	number := strings.ToLower(strings.TrimSpace(string(text)))
	size := ByteSize(1)

	for _, unit := range byteUnits {
		if rest, ok := strings.CutSuffix(number, strings.ToLower(unit.name)); ok {
			number, size = strings.TrimSpace(rest), unit.size

			break
		}
	}

	amount, ok := new(big.Rat).SetString(number)
	if !ok || strings.Trim(number, "0123456789.") != "" { // Rat also reads 1/2 and 1e3
		return valueError("not a size, such as 10MB or 512KiB")
	}

	amount.Mul(amount, new(big.Rat).SetInt64(int64(size)))

	if !amount.IsInt() {
		return valueError("not a whole number of bytes")
	}

	if !amount.Num().IsInt64() {
		return valueError("too large")
	}

	*b = ByteSize(amount.Num().Int64())

	return nil
}
