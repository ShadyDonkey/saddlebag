package config

import (
	"encoding/json/v2"
	"fmt"
	"log/slog"
	"reflect"
	"time"
)

const redacted = "[redacted]"

// Env is a setting that the file can give as a value, such as 8080, or as an environment variable, such as "${PORT}".
// Plain text settings don't need it, because they can always use variables.
type Env[T EnvValue] struct {
	value T
	set   bool
}

// EnvValue is what an Env can hold.
type EnvValue interface {
	string | bool |
		int | int8 | int16 | int32 | int64 |
		uint | uint8 | uint16 | uint32 | uint64 |
		float32 | float64
}

// Value returns an Env that holds the value, for a default in code.
func Value[T EnvValue](value T) Env[T] {
	return Env[T]{value: value, set: true}
}

// Get returns the value.
func (e Env[T]) Get() T {
	return e.value
}

// String returns the value as text. Use Secret for a value that must stay hidden.
func (e Env[T]) String() string {
	return fmt.Sprint(e.value)
}

// LogValue logs the value.
func (e Env[T]) LogValue() slog.Value {
	return slog.AnyValue(e.value)
}

// MarshalText returns the value as text.
func (e Env[T]) MarshalText() ([]byte, error) {
	return []byte(e.String()), nil
}

// MarshalJSON returns the value as JSON, so that numbers stay numbers.
func (e Env[T]) MarshalJSON() ([]byte, error) {
	return json.Marshal(e.value)
}

// UnmarshalText reads the value from text.
func (e *Env[T]) UnmarshalText(text []byte) error {
	var value T

	if err := parsePlain(reflect.ValueOf(&value).Elem(), string(text)); err != nil {
		return err
	}

	*e = Value(value)

	return nil
}

// Secret is text that is hidden when it's printed, logged, or marshaled.
type Secret struct {
	// This is a pointer because fmt can't call Secret's methods in an unexported field, but it doesn't follow pointers.
	value *string
}

// NewSecret returns a Secret that holds the value, for a default in code.
func NewSecret(value string) Secret {
	if value == "" {
		return Secret{}
	}

	return Secret{value: &value}
}

// Get returns the real value.
func (s Secret) Get() string {
	if s.value == nil {
		return ""
	}

	return *s.value
}

// String always returns "[redacted]".
func (s Secret) String() string {
	return redacted
}

// Format prints "[redacted]" for every fmt verb.
func (s Secret) Format(state fmt.State, _ rune) {
	_, _ = state.Write([]byte(redacted))
}

// LogValue logs "[redacted]".
func (s Secret) LogValue() slog.Value {
	return slog.StringValue(redacted)
}

// MarshalText always returns "[redacted]".
func (s Secret) MarshalText() ([]byte, error) {
	return []byte(redacted), nil
}

// UnmarshalText reads the real value.
func (s *Secret) UnmarshalText(text []byte) error {
	*s = NewSecret(string(text))

	return nil
}

// Secrets is a list of secrets, such as the keys for the seal package. Each one is hidden like a Secret.
type Secrets []Secret

// Get returns the real values.
func (s Secrets) Get() []string {
	values := make([]string, len(s))
	for i, secret := range s {
		values[i] = secret.Get()
	}

	return values
}

// Duration is a length of time, such as "30s" or "1h30m".
type Duration time.Duration

// Get returns the value as a time.Duration.
func (d Duration) Get() time.Duration {
	return time.Duration(d)
}

// String returns the value as text, such as "1h0m0s".
func (d Duration) String() string {
	return time.Duration(d).String()
}

// MarshalText returns the same text as String.
func (d Duration) MarshalText() ([]byte, error) {
	return []byte(d.String()), nil
}

// UnmarshalText reads the units that time.ParseDuration does, such as ms, s, m, and h.
func (d *Duration) UnmarshalText(text []byte) error {
	value, err := time.ParseDuration(string(text))
	if err != nil {
		return valueError("not a duration, such as 30s or 1h30m")
	}

	*d = Duration(value)

	return nil
}
