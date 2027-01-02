package config

import (
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"
)

type (
	// loader fills in the app's struct and collects every problem along the way.
	loader struct {
		problems []problem
		decoded  int             // how many problems there were before any Validate ran
		skip     map[string]bool // sections that Validate isn't called on, because the file has no values for them
	}

	// result says whether the file gives a setting a value. Empty text and unset variables don't count.
	result struct {
		given bool
		unset string // the variable that isn't set, if that's the reason
	}
)

func (l *loader) add(path string, err error) {
	l.problems = append(l.problems, problem{path: path, err: err})
}

// addWrongKind reports a section or list that is something else in the file. It can't be checked any further.
func (l *loader) addWrongKind(path, message string) {
	l.add(path, errors.New(message))
	l.skip[path] = true
}

// section fills in a struct from one section of the file and reports unknown settings.
func (l *loader) section(v reflect.Value, tree map[string]any, path string, external bool) {
	unknown := maps.Clone(tree)
	l.fields(v, tree, unknown, path, external)

	for _, name := range slices.Sorted(maps.Keys(unknown)) {
		l.add(join(path, name), errors.New("unknown setting"))
	}
}

// fields fills in a struct's fields and removes the settings it finds from unknown.
func (l *loader) fields(v reflect.Value, tree, unknown map[string]any, path string, external bool) {
	fields, _ := fieldsOf(v.Type(), external)

	for _, f := range fields {
		target := v.Field(f.index)

		if f.embedded {
			l.fields(target, tree, unknown, path, external)

			continue
		}

		key, found := findKey(unknown, f.name)
		path := join(path, f.name)
		f.external = f.external || external

		if section, inList := sectionIn(target.Type()); section != nil && !inList && !found {
			l.missingSection(target, path, f)

			continue
		}

		var r result

		if found {
			delete(unknown, key)

			before := len(l.problems)
			r = l.set(target, tree[key], path, f.external)

			if len(l.problems) > before {
				continue
			}
		}

		if !r.given && !f.external {
			l.useDefault(target, path, f, r)
		}
	}
}

// findKey looks for a setting's exact name, then for the same name in any case.
func findKey(tree map[string]any, name string) (key string, found bool) {
	if _, found := tree[name]; found {
		return name, true
	}

	for _, key := range slices.Sorted(maps.Keys(tree)) {
		if strings.EqualFold(key, name) {
			return key, true
		}
	}

	return "", false
}

// useDefault handles a setting without a value. A default set in code beats the one in the tag.
func (l *loader) useDefault(target reflect.Value, path string, f field, r result) {
	switch {
	case !target.IsZero():
	case f.hasDefault:
		_ = setText(alloc(target), f.def) // checkDefault already tried it
	case f.optional:
	case r.unset != "":
		l.add(path, fmt.Errorf("required, but ${%s} is not set", r.unset))
	default:
		l.add(path, errors.New("required"))
	}
}

// missingSection handles a section that isn't in the file.
func (l *loader) missingSection(target reflect.Value, path string, f field) {
	if f.external || (f.optional && target.Kind() == reflect.Pointer) {
		l.skip[path] = true

		return
	}

	// This fills in the section's defaults. If the section is required, it also reports each missing setting.
	before := len(l.problems)
	l.section(alloc(target), nil, path, false)

	if f.optional {
		l.problems = l.problems[:before]
		l.skip[path] = true
	}
}

// alloc follows pointers to the value they point to and creates any that are nil.
func alloc(v reflect.Value) reflect.Value {
	for v.Kind() == reflect.Pointer {
		if v.IsNil() {
			v.Set(reflect.New(v.Type().Elem()))
		}

		v = v.Elem()
	}

	return v
}

// set stores a value from the file. If the file doesn't give a value, target keeps what it had.
func (l *loader) set(target reflect.Value, value any, path string, external bool) result {
	t := target.Type()

	if when, ok := value.(time.Time); ok && t == timeType {
		target.Set(reflect.ValueOf(when))

		return result{given: true}
	}

	switch kind := t.Kind(); {
	case kind == reflect.Pointer:
		return l.setPointer(target, value, path, external)
	case isText(t) || isPlain(t):
		return l.setSingle(target, value, path)
	case kind == reflect.Struct:
		if tree, ok := value.(map[string]any); ok {
			l.section(target, tree, path, external)
		} else {
			l.addWrongKind(path, "not a section")
		}
	case kind == reflect.Slice || kind == reflect.Array:
		l.setList(target, value, path, external)
	case kind == reflect.Map && t.Key().Kind() == reflect.String:
		l.setMap(target, value, path, external)
	case kind == reflect.Interface && t.NumMethod() == 0:
		target.Set(reflect.ValueOf(l.expandAll(value, path)))
	default: // only in an external struct, because checkSection rejects it anywhere else
		l.add(path, fmt.Errorf("%s can't be a setting", t))
	}

	return result{given: true}
}

func (l *loader) setPointer(target reflect.Value, value any, path string, external bool) result {
	pointer := target
	if target.IsNil() {
		pointer = reflect.New(target.Type().Elem())
	}

	r := l.set(pointer.Elem(), value, path, external)
	if r.given {
		target.Set(pointer)
	}

	return r
}

func (l *loader) setSingle(target reflect.Value, value any, path string) result {
	text, isString := value.(string)

	if isString {
		expanded, unset, err := expand(text)
		if err != nil {
			l.add(path, err)

			return result{}
		}

		if unset != "" || expanded == "" {
			return result{unset: unset}
		}

		text = expanded
	} else {
		text = textOf(value)
	}

	var err error

	switch value.(type) {
	case []any, map[string]any:
		err = errors.New("not a single value")
	default:
		if isText(target.Type()) {
			err = setText(target, text)
		} else {
			err = setPlain(target, value, text)
		}
	}

	if err != nil {
		l.add(path, err)
	}

	return result{given: true}
}

func (l *loader) setList(target reflect.Value, value any, path string, external bool) {
	values, ok := value.([]any)
	if !ok {
		l.addWrongKind(path, "not a list")

		return
	}

	list := reflect.New(target.Type()).Elem()

	if target.Kind() == reflect.Slice {
		list.Set(reflect.MakeSlice(target.Type(), len(values), len(values)))
	} else if len(values) != list.Len() {
		l.add(path, fmt.Errorf("must have %d values", list.Len()))

		return
	}

	for i, value := range values {
		l.setItem(list.Index(i), value, item(path, i), external)
	}

	target.Set(list)
}

// setMap adds the file's values to those already in the map.
func (l *loader) setMap(target reflect.Value, value any, path string, external bool) {
	values, ok := value.(map[string]any)
	if !ok {
		l.addWrongKind(path, "not a section")

		return
	}

	if target.IsNil() {
		target.Set(reflect.MakeMap(target.Type()))
	}

	for _, name := range slices.Sorted(maps.Keys(values)) {
		key := reflect.ValueOf(name).Convert(target.Type().Key())
		value := reflect.New(target.Type().Elem()).Elem()

		if existing := target.MapIndex(key); existing.IsValid() {
			value.Set(existing)
		}

		l.setItem(value, values[name], join(path, name), external)
		target.SetMapIndex(key, value)
	}
}

// setItem stores a value in a list or map. Unlike a setting, it can be empty, but its variables must be set.
func (l *loader) setItem(target reflect.Value, value any, path string, external bool) {
	before := len(l.problems)
	r := l.set(target, value, path, external)

	switch {
	case r.unset != "":
		l.add(path, notSet(r.unset))
	case !r.given && len(l.problems) == before:
		if err := setText(alloc(target), ""); err != nil {
			l.add(path, err)
		}
	}
}

// expandAll fills in the variables of a value whose field can hold anything.
func (l *loader) expandAll(value any, path string) any {
	switch value := value.(type) {
	case string:
		expanded, unset, err := expand(value)
		if unset != "" {
			err = notSet(unset)
		}

		if err != nil {
			l.add(path, err)
		}

		return expanded
	case []any:
		for i := range value {
			value[i] = l.expandAll(value[i], item(path, i))
		}
	case map[string]any:
		for name := range value {
			value[name] = l.expandAll(value[name], join(path, name))
		}
	}

	return value
}

func notSet(variable string) error {
	return fmt.Errorf("${%s} is not set", variable)
}

func join(path, name string) string {
	if path == "" || name == "" {
		return path + name
	}

	return path + "." + name
}

func item(path string, index int) string {
	return path + "[" + strconv.Itoa(index) + "]"
}
