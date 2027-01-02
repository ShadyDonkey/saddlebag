package config

import (
	"errors"
	"reflect"
	"slices"
	"strings"
)

type (
	validator interface {
		Validate() error
	}

	// fieldError is an error that belongs to one setting.
	fieldError struct {
		name string
		err  error
	}
)

func (e *fieldError) Error() string {
	return e.name + ": " + e.err.Error()
}

func (e *fieldError) Unwrap() error {
	return e.err
}

// Join returns several problems as one error, so that a Validate method can report them all. It ignores nil errors, and
// returns nil if there are no others.
func Join(checks ...error) error {
	return errors.Join(checks...)
}

// Check returns an error with the message if ok is false. The name is the setting's name in the file, such as "port".
//
// The message is shown as it is, so don't put a secret in it.
func Check(ok bool, name, message string) error {
	if ok {
		return nil
	}

	return Field(name, errors.New(message))
}

// Required returns an error if the value is empty. Use it for a setting that is only needed in some cases.
//
// A plain 0 or false counts as empty, because Go can't tell whether the file set it. Use Env if they should count as
// values.
func Required(name string, value any) error {
	v := reflect.ValueOf(value)

	empty := !v.IsValid() || v.IsZero()
	if !empty && (v.Kind() == reflect.Slice || v.Kind() == reflect.Map) {
		empty = v.Len() == 0
	}

	return Check(!empty, name, "required")
}

// Field adds a setting's name to an error you already have. It returns nil if err is nil.
func Field(name string, err error) error {
	if err == nil {
		return nil
	}

	return &fieldError{name: name, err: err}
}

// validate calls Validate on every section inside v, then on v itself.
func (l *loader) validate(v reflect.Value, path string) {
	fields, _ := fieldsOf(v.Type(), false)

	for _, f := range fields {
		l.validateIn(v.Field(f.index), join(path, f.name), f.external)
	}

	l.callValidate(v, path)
}

// validateIn finds the sections in a field, which can be inside pointers, lists, and maps.
func (l *loader) validateIn(v reflect.Value, path string, external bool) {
	if section, _ := sectionIn(v.Type()); section == nil || l.skip[path] {
		return
	}

	switch v.Kind() { //nolint:exhaustive // sectionIn only finds sections in these kinds
	case reflect.Struct:
		if external {
			l.callValidate(v, path)
		} else {
			l.validate(v, path)
		}
	case reflect.Pointer:
		if !v.IsNil() {
			l.validateIn(v.Elem(), path, external)
		}
	case reflect.Slice, reflect.Array:
		for i := range v.Len() {
			l.validateIn(v.Index(i), item(path, i), external)
		}
	case reflect.Map:
		names := v.MapKeys()
		slices.SortFunc(names, func(a, b reflect.Value) int { return strings.Compare(a.String(), b.String()) })

		for _, name := range names {
			// A value inside a map can't be changed, so a Validate method with a pointer receiver needs a copy.
			section := reflect.New(v.Type().Elem()).Elem()
			section.Set(v.MapIndex(name))

			l.validateIn(section, join(path, name.String()), external)
		}
	}
}

func (l *loader) callValidate(v reflect.Value, path string) {
	if !v.Addr().CanInterface() { // an embedded struct with an unexported type
		return
	}

	if section, ok := reflect.TypeAssert[validator](v.Addr()); ok {
		l.addChecked(path, section.Validate())
	}
}

// addChecked adds the problems from one of the app's own checks. It skips those that are already known, and those about
// a setting that the file got wrong, because the check didn't see its real value.
func (l *loader) addChecked(path string, err error) {
	for _, p := range split(path, err) {
		known := slices.ContainsFunc(
			l.problems, func(other problem) bool {
				return p.path == other.path && p.err.Error() == other.err.Error()
			},
		)

		wrong := p.path != path && slices.ContainsFunc(
			l.problems[:l.decoded], func(other problem) bool {
				return p.path == other.path
			},
		)

		if !known && !wrong {
			l.problems = append(l.problems, p)
		}
	}
}

// split turns an error from one of the app's own checks into one problem for each setting.
func split(path string, err error) []problem {
	if err == nil {
		return nil
	}

	// Not errors.As: it looks inside other errors and would drop the rest of their text.
	if field, ok := err.(*fieldError); ok { //nolint:errorlint // see above
		return split(join(path, field.name), field.err)
	}

	if group, ok := err.(interface{ Unwrap() []error }); ok {
		errs := group.Unwrap()

		// Only split what Join made, because any other error has text of its own.
		if len(errs) > 0 && err.Error() == errors.Join(errs...).Error() {
			var problems []problem
			for _, err := range errs {
				problems = append(problems, split(path, err)...)
			}

			return problems
		}
	}

	return []problem{{path: path, err: err}}
}
