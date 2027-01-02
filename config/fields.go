package config

import (
	"encoding"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"time"
)

var (
	textType = reflect.TypeFor[encoding.TextUnmarshaler]()
	timeType = reflect.TypeFor[time.Time]()
)

type (
	// field is a struct field that holds a setting or a section.
	field struct {
		name     string // the setting's name in the file
		index    int
		embedded bool // its fields belong to the struct around it, as in Go
		rules
	}

	// rules are what a field's config tag says.
	rules struct {
		optional   bool
		external   bool
		hasDefault bool
		def        string
	}
)

// fieldsOf returns a struct's fields, without the ones the app hides with toml:"-". It ignores the config tags of an
// external struct, because they belong to another package.
func fieldsOf(t reflect.Type, external bool) ([]field, []problem) {
	var (
		fields   []field
		problems []problem
	)

	for i := range t.NumField() {
		f := t.Field(i)
		tag := f.Tag.Get("toml")
		name, _, _ := strings.Cut(tag, ",")
		unnamed := f.Anonymous && name == ""
		embedded := unnamed && isSection(f.Type)

		if tag == "-" || (!f.IsExported() && !embedded) {
			continue
		}

		if name == "" && !embedded {
			name = strings.ToLower(f.Name)
		}

		var r rules

		if !external {
			var err error

			r, err = parseRules(f.Tag.Get("config"))

			switch {
			case err != nil:
			case embedded && (r.optional || r.external):
				err = errors.New("an embedded struct needs a toml name to have a config tag")
			case unnamed && f.Type.Kind() == reflect.Pointer:
				err = errors.New("an embedded pointer needs a toml name")
			}

			if err != nil {
				problems = append(problems, problem{path: f.Name, err: err})
			}
		}

		fields = append(fields, field{name: name, index: i, embedded: embedded, rules: r})
	}

	return fields, problems
}

func parseRules(tag string) (rules, error) {
	var r rules

	for tag != "" {
		if def, ok := strings.CutPrefix(tag, "default="); ok {
			if def == "" {
				return r, errors.New("empty default: use optional instead")
			}

			r.hasDefault, r.def = true, def

			return r, nil // a default can have commas, so it's the rest of the tag
		}

		rule, rest, _ := strings.Cut(tag, ",")

		switch rule {
		case "optional":
			r.optional = true
		case "external":
			r.external = true
		default:
			return r, fmt.Errorf("unknown rule %q: use optional, external, or default=value", rule)
		}

		tag = rest
	}

	return r, nil
}

// checkSection finds mistakes in the app's own structs, because Go doesn't check tags when it builds an app.
// The parents are the structs around this one.
func checkSection(t reflect.Type, path string, parents []reflect.Type) []problem {
	fields, problems := fieldsOf(t, false)
	for i := range problems {
		problems[i].path = join(path, problems[i].path)
	}

	add := func(path string, err error) {
		problems = append(problems, problem{path: path, err: err})
	}

	if method := reflect.New(t).MethodByName("Validate"); method.IsValid() {
		if _, ok := reflect.TypeAssert[func() error](method); !ok {
			add(path, fmt.Errorf("Validate must be func() error, not %s", method.Type()))
		}
	}

	parents = append(parents, t)

	for _, f := range fields {
		fieldType := t.Field(f.index).Type
		path := join(path, f.name)
		section, inList := sectionIn(fieldType)

		if f.hasDefault {
			if err := checkDefault(fieldType, f.def); err != nil {
				add(path, err)
			}
		}

		switch {
		case f.external && section == nil:
			add(path, errors.New("external only works on a struct"))
		case f.external:
		case section == nil:
			if !isSupported(fieldType) {
				add(path, fmt.Errorf(`%s can't be a setting: tag it toml:"-"`, fieldType))
			}
		case slices.Contains(parents, section):
			if !inList && (!f.optional || fieldType.Kind() != reflect.Pointer) {
				add(path, errors.New("a section inside itself must be an optional pointer"))
			}
		default:
			problems = append(problems, checkSection(section, path, parents)...)
		}
	}

	return problems
}

func checkDefault(t reflect.Type, def string) error {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}

	if !isText(t) && !isPlain(t) {
		return errors.New("a default only works on a single value: set it in code before loading")
	}

	if err := setText(reflect.New(t).Elem(), def); err != nil {
		return fmt.Errorf("default %q is %w", def, err)
	}

	return nil
}

// sectionIn returns the struct inside pointers, lists, and maps, or nil if there is none.
func sectionIn(t reflect.Type) (section reflect.Type, inList bool) {
	for {
		switch {
		case isSection(t):
			return t, inList
		case isText(t):
			return nil, false
		}

		switch t.Kind() { //nolint:exhaustive // no other kind holds a struct
		case reflect.Pointer:
		case reflect.Slice, reflect.Array, reflect.Map:
			inList = true
		default:
			return nil, false
		}

		t = t.Elem()
	}
}

// isSection reports whether a type is a struct with settings in it, and not a single value such as a Secret.
func isSection(t reflect.Type) bool {
	return t.Kind() == reflect.Struct && !isText(t)
}

// isText reports whether a type reads its own value from text, as Secret and Duration do.
func isText(t reflect.Type) bool {
	return reflect.PointerTo(t).Implements(textType)
}

// isPlain reports whether a type is text, a number, or true or false.
func isPlain(t reflect.Type) bool {
	switch t.Kind() { //nolint:exhaustive // every other kind isn't plain
	case reflect.String, reflect.Bool,
		reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64,
		reflect.Float32, reflect.Float64:
		return true
	default:
		return false
	}
}

// isSupported reports whether a type without a section in it can hold a setting.
func isSupported(t reflect.Type) bool {
	if isText(t) || isPlain(t) {
		return true
	}

	switch t.Kind() { //nolint:exhaustive // every other kind isn't supported
	case reflect.Interface:
		return t.NumMethod() == 0
	case reflect.Map:
		return t.Key().Kind() == reflect.String && isSupported(t.Elem())
	case reflect.Pointer, reflect.Slice, reflect.Array:
		return isSupported(t.Elem())
	default:
		return false
	}
}
