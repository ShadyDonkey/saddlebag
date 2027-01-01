package config

import (
	"errors"
	"os"
	"regexp"
	"strings"
)

var (
	// An escaped ${, or a ${ with everything up to its }.
	variable = regexp.MustCompile(`\$\$\{|\$\{[^}]*}?`)

	validVariable = regexp.MustCompile(`^\$\{[A-Za-z_][A-Za-z0-9_]*}$`)
)

// expand replaces each ${NAME} with its environment variable and $${ with ${. Any other $ stays as it is. It also
// returns the name of the first variable that isn't set.
func expand(text string) (expanded, unset string, err error) {
	expanded = variable.ReplaceAllStringFunc(
		text, func(match string) string {
			if match == "$${" {
				return "${"
			}

			if !validVariable.MatchString(match) {
				err = errors.New("has a ${ without a variable name and }: for a real ${, write $${")

				return ""
			}

			name := strings.Trim(match, "${}")

			value, ok := os.LookupEnv(name)
			if !ok && unset == "" {
				unset = name
			}

			return value
		},
	)
	if err != nil {
		return "", "", err
	}

	return expanded, unset, nil
}
