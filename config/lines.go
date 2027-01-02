package config

import (
	"cmp"
	"strings"

	"github.com/pelletier/go-toml/v2/unstable"
)

// lineFinder goes through a file's keys in order and notes the line of each setting. The TOML library doesn't give the
// lines when it reads the values.
type lineFinder struct {
	parser unstable.Parser
	lines  map[string]int // by path, such as web.port
	items  map[string]int // how many [[sections]] each list has so far
}

// addLines gives each problem the line of its setting, if the file has one.
func addLines(problems []problem, data []byte) {
	lines := findLines(data)

	for i, p := range problems {
		problems[i].line = cmp.Or(lines[p.path], lines[strings.ToLower(p.path)])
	}
}

func findLines(data []byte) map[string]int {
	f := lineFinder{lines: make(map[string]int), items: make(map[string]int)}
	f.parser.Reset(data)

	section := ""

	for f.parser.NextExpression() {
		switch node := f.parser.Expression(); node.Kind { //nolint:exhaustive // comments have no settings
		case unstable.Table, unstable.ArrayTable:
			section = f.keys(node, "")
		case unstable.KeyValue:
			f.value(node.Value(), f.keys(node, section))
		}
	}

	return f.lines
}

// keys notes the line of each part of a key, such as web and port in web.port, and returns the whole path.
func (f *lineFinder) keys(node *unstable.Node, path string) string {
	for keys := node.Key(); keys.Next(); {
		path = join(path, string(keys.Node().Data))
		f.note(path, keys.Node())

		if node.Kind == unstable.ArrayTable && keys.IsLast() {
			f.items[path]++
		}

		if count := f.items[path]; count > 0 {
			path = item(path, count-1)
			f.note(path, keys.Node())
		}
	}

	return path
}

// value notes the lines of the settings inside a list or a section in braces.
func (f *lineFinder) value(node *unstable.Node, path string) {
	index := 0
	listLine := f.lines[path]

	for children := node.Children(); children.Next(); {
		switch child := children.Node(); {
		case child.Kind == unstable.Comment:
		case node.Kind == unstable.InlineTable:
			f.value(child.Value(), f.keys(child, path))
		case node.Kind == unstable.Array:
			path := item(path, index)

			if child.Kind == unstable.Array {
				f.lines[path] = listLine // the library gives no position for a list inside a list
			} else {
				f.note(path, child)
			}

			f.value(child, path)

			index++
		}
	}
}

// note also notes the path in lower case, because a file can write a setting's name in any case.
func (f *lineFinder) note(path string, node *unstable.Node) {
	line := f.parser.Shape(node.Raw).Start.Line

	for _, path := range []string{path, strings.ToLower(path)} {
		if _, ok := f.lines[path]; !ok {
			f.lines[path] = line
		}
	}
}
