package config

import (
	"encoding"
	"errors"
	"fmt"
	"math"
	"reflect"
	"strconv"
	"strings"
	"time"
)

// valueError says what's wrong with a value, without including the value.
type valueError string

func (e valueError) Error() string {
	return string(e)
}

// textOf returns the text of a number, true or false, or date from the file.
func textOf(value any) string {
	if when, ok := value.(time.Time); ok {
		return when.Format(time.RFC3339Nano)
	}

	return fmt.Sprint(value)
}

// setText stores text in a type that reads text, or in a plain one. Errors never include the text, because it can be a
// secret.
func setText(target reflect.Value, text string) error {
	reader, ok := reflect.TypeAssert[encoding.TextUnmarshaler](target.Addr())
	if !ok {
		return parsePlain(target, text)
	}

	err := reader.UnmarshalText([]byte(text))

	switch _, safe := errors.AsType[valueError](err); {
	case err == nil || safe:
		return err
	case target.Type() == timeType:
		return errors.New("not a date and time")
	}

	// An error from another package can still help, such as: unknown level "loud": use debug, info, warn, or error.
	message := strings.ReplaceAll(err.Error(), strconv.Quote(text), "[hidden]")
	if strings.Contains(message, text) {
		return errors.New("not valid")
	}

	return errors.New(message)
}

// setPlain stores a value from the file in a plain Go type. The file must use the same type, so "80" isn't a number.
func setPlain(target reflect.Value, value any, text string) error {
	kind := target.Kind()
	matches := false

	switch value := value.(type) {
	case string:
		matches = kind == reflect.String

		if !matches && strings.Contains(value, "${") {
			return fmt.Errorf("%w: use config.Env for a variable here", notA(kind))
		}
	case bool:
		matches = kind == reflect.Bool
	case int64:
		matches = kind != reflect.String && kind != reflect.Bool
	case float64:
		matches = target.CanFloat()
	}

	if !matches {
		return notA(kind)
	}

	return parsePlain(target, text)
}

// parsePlain reads text into a plain Go type.
func parsePlain(target reflect.Value, text string) error {
	var err error

	switch {
	case target.Kind() == reflect.String:
		target.SetString(text)
	case target.Kind() == reflect.Bool:
		var value bool
		if value, err = strconv.ParseBool(text); err == nil {
			target.SetBool(value)
		}
	case target.CanInt():
		var value int64
		if value, err = strconv.ParseInt(text, 10, target.Type().Bits()); err == nil {
			target.SetInt(value)
		}
	case target.CanUint():
		var value uint64
		if value, err = strconv.ParseUint(text, 10, target.Type().Bits()); err == nil {
			target.SetUint(value)
		}
	default:
		var value float64

		value, err = strconv.ParseFloat(text, target.Type().Bits())
		if math.IsNaN(value) {
			err = strconv.ErrSyntax
		}

		if err == nil {
			target.SetFloat(value)
		}
	}

	switch {
	case err == nil:
		return nil
	case errors.Is(err, strconv.ErrRange):
		return valueError("too large or too small")
	default:
		return notA(target.Kind())
	}
}

func notA(kind reflect.Kind) error {
	switch kind { //nolint:exhaustive // the rest are whole numbers
	case reflect.String:
		return valueError("not text")
	case reflect.Bool:
		return valueError("not true or false")
	case reflect.Float32, reflect.Float64:
		return valueError("not a number")
	default:
		return valueError("not a whole number")
	}
}
