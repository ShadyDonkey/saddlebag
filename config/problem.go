package config

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

type (
	problem struct {
		line int    // 0 if the setting isn't in the file
		path string // such as web.port, or empty for the whole file
		err  error
	}

	loadError struct {
		name     string // the file's name
		problems []problem
	}
)

func (p problem) String() string {
	text := p.err.Error()

	if p.path != "" {
		text = p.path + ": " + text
	}

	if p.line > 0 {
		text = "line " + strconv.Itoa(p.line) + ": " + text
	}

	return text
}

func (e *loadError) Error() string {
	var text strings.Builder

	if len(e.problems) == 1 {
		_, _ = fmt.Fprintf(&text, "config: %s: 1 problem:", e.name)
	} else {
		_, _ = fmt.Fprintf(&text, "config: %s: %d problems:", e.name, len(e.problems))
	}

	for _, p := range e.problems {
		text.WriteString("\n" + p.String())
	}

	return text.String()
}

// Unwrap lets errors.Is find the errors that the app's own checks returned.
func (e *loadError) Unwrap() []error {
	errs := make([]error, len(e.problems))
	for i, p := range e.problems {
		errs[i] = p.err
	}

	return errs
}

// sortByLine puts problems in the same order as the file. Those without a line come last.
func sortByLine(problems []problem) {
	slices.SortStableFunc(
		problems, func(a, b problem) int {
			if a.line == 0 || b.line == 0 {
				return cmp.Compare(b.line, a.line)
			}

			return cmp.Compare(a.line, b.line)
		},
	)
}
