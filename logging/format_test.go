package logging

import (
	"testing"
)

func TestFormatUnmarshalText(t *testing.T) {
	for text, want := range map[string]Format{
		"json":   JSON,
		"TEXT":   Text,
		"Pretty": Pretty,
	} {
		var format Format
		if err := format.UnmarshalText([]byte(text)); err != nil || format != want {
			t.Errorf("%q: got %s, %v", text, format, err)
		}
	}

	for _, text := range []string{"", "xml"} {
		if err := new(Format).UnmarshalText([]byte(text)); err == nil {
			t.Errorf("%q: no error", text)
		}
	}
}
