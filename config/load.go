package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"

	"github.com/pelletier/go-toml/v2"
)

// Load reads the file at path into cfg, which must be a pointer to a struct. The file's extension must be .toml.
//
// Every setting is required unless its config tag says otherwise. The error lists every problem at once. If there is an
// error, don't use cfg.
func Load(path string, cfg any, opts ...Option) error {
	if ext := filepath.Ext(path); !strings.EqualFold(ext, ".toml") {
		return fmt.Errorf("config: %s: unknown file extension %q: use .toml, or call LoadTOML", path, ext)
	}

	return LoadTOML(path, cfg, opts...)
}

// LoadTOML is like Load, for a TOML file with any other extension.
func LoadTOML(path string, cfg any, opts ...Option) error {
	o := newOptions(opts)

	data, err := os.ReadFile(path) //nolint:gosec // the app chooses the path
	if errors.Is(err, fs.ErrNotExist) && o.defaultsIfMissing {
		return parse(path+" (not found)", nil, cfg, o)
	}

	if err != nil {
		return fmt.Errorf("config: %w", err)
	}

	return parse(path, data, cfg, o)
}

// ParseTOML is like Load, for settings that are already in memory, such as in a test.
func ParseTOML(data []byte, cfg any, opts ...Option) error {
	return parse("settings", data, cfg, newOptions(opts))
}

func parse(name string, data []byte, cfg any, o options) error {
	v := reflect.ValueOf(cfg)
	if v.Kind() != reflect.Pointer || v.IsNil() || !isSection(v.Type().Elem()) {
		return fmt.Errorf("config: cfg must be a pointer to a struct, not %T", cfg)
	}

	v = v.Elem()

	if problems := checkSection(v.Type(), "", nil); len(problems) > 0 {
		return &loadError{name: v.Type().String() + "'s struct tags", problems: problems}
	}

	tree := make(map[string]any)
	if err := toml.Unmarshal(data, &tree); err != nil {
		return syntaxError(name, err)
	}

	l := loader{skip: make(map[string]bool)}
	l.section(v, tree, "", false)
	l.decoded = len(l.problems)
	l.validate(v, "")

	for _, validate := range o.validators {
		l.addChecked("", validate())
	}

	if len(l.problems) == 0 {
		return nil
	}

	addLines(l.problems, data)
	sortByLine(l.problems)

	return &loadError{name: name, problems: l.problems}
}

// syntaxError leaves out the library's own message, because it can include the setting's value.
func syntaxError(name string, err error) error {
	decodeErr, ok := errors.AsType[*toml.DecodeError](err)
	if !ok {
		return fmt.Errorf("config: %s: not valid TOML", name)
	}

	line, column := decodeErr.Position()

	return fmt.Errorf("config: %s: line %d, column %d: not valid TOML", name, line, column)
}
