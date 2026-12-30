package seal

import (
	"testing"
)

func TestAlgorithmNumbers(t *testing.T) {
	for algorithm, want := range map[Algorithm]byte{
		AES256GCM: 1,
	} {
		if byte(algorithm) != want {
			t.Errorf("got %d, want %d", algorithm, want)
		}
	}
}
