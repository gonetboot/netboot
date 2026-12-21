// Copyright Netboot Authors
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
// http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

// Package envfile reads a file of settings that has one on each line, as NAME=value.
//
// Lines that are empty or begin with # do not count. A value can stand in quotes, which keeps the
// blanks at its ends. A $ in it is only a $, and a # only a #: passwords have both.
package envfile

import (
	"fmt"
	"regexp"
	"strings"
)

var (
	name = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

	// What a backslash is in front of, where it is no part of a value itself.
	anything = regexp.MustCompile(`\\(.)`)
	special  = regexp.MustCompile("\\\\([\"\\\\$`])")
)

// Parse is what a file says. A backslash in it is only a backslash, as in C:\ProgramData.
//
// An error only names the line, since what is on it may be a password.
func Parse(text string) (map[string]string, error) {
	return parse(text, func(_, value string) string { return value })
}

// ParseService is Parse for the file of a service, and takes a backslash for what systemd does.
func ParseService(text string) (map[string]string, error) {
	return parse(text, func(quote, value string) string {
		switch quote {
		case "":
			return anything.ReplaceAllString(value, "$1")
		case `"`:
			return special.ReplaceAllString(value, "$1")
		}
		return value
	})
}

func parse(text string, unescape func(quote, value string) string) (map[string]string, error) {
	text = strings.TrimPrefix(text, "\ufeff") // Some editors on Windows put that first.
	values := map[string]string{}
	for i, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || line[0] == '#' {
			continue
		}
		key, value, found := strings.Cut(line, "=")
		key, value = strings.TrimSpace(key), strings.TrimSpace(value)
		if !found || !name.MatchString(key) {
			return nil, fmt.Errorf("line %d is not NAME=value", i+1)
		}
		quote := ""
		if value != "" && (value[0] == '"' || value[0] == '\'') {
			quote = value[:1]
			if len(value) == 1 || !strings.HasSuffix(value, quote) {
				return nil, fmt.Errorf("the value on line %d begins with a quote and does not end with one", i+1)
			}
			value = value[1 : len(value)-1]
		}
		values[key] = unescape(quote, value)
	}
	return values, nil
}
