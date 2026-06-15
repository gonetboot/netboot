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

package inventoryfile

import (
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"maps"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"gopkg.in/yaml.v3"
)

const about = `# An inventory of Netboot. "netboot apply" makes a server have what is in here, and with --dry-run
# it only says what that would change.
#
# The passwords that are in variables and in templates are in here too.

`

// Write writes an inventory, the same one always in the same words. It is read back first, so
// that nobody is given a file that says something else than what it was made of.
func (f *File) Write(to io.Writer) error {
	text := about
	for _, part := range said(reflect.ValueOf(*f), "") {
		if !strings.HasSuffix(text, "\n\n") { // One line more would belong to a text that ends in empty ones.
			text += "\n"
		}
		text += part + "\n"
	}
	back, err := Read(strings.NewReader(text))
	if err != nil || !reflect.DeepEqual(back, f) {
		return errors.Join(errors.New("there is something in this inventory that cannot be written down"), err)
	}
	_, err = io.WriteString(to, text)
	return err
}

// said is the parts of something that have anything in them, each behind the name that it has in
// a file.
func said(thing reflect.Value, indent string) (parts []string) {
	for field, value := range thing.Fields() {
		if !value.IsZero() {
			parts = append(parts, field.Tag.Get("yaml")+":"+behind(value, indent))
		}
	}
	return parts
}

// behind is a value as it stands behind its name, or behind the dash of a list: on the same line
// or on those below it. The indent is that of what it stands behind.
//
// The library writes YAML as well. But some text comes back from it as something else or not at
// all, and an answer file that has a space at the end of a line becomes one long line. So it is
// only asked for what fits on one.
func behind(value reflect.Value, indent string) string {
	var lines []string
	begins, nothing := "\n"+indent+"  ", " []"
	switch value.Kind() {
	case reflect.String:
		return " " + quoted(value.String(), indent+"  ")
	case reflect.Slice:
		for _, item := range value.Seq2() {
			lines = append(lines, "-"+behind(item, indent+"  "))
		}
	case reflect.Map:
		nothing = " {}"
		values := value.Interface().(map[string]string)
		for _, name := range slices.Sorted(maps.Keys(values)) {
			lines = append(lines, onOneLine(name)+": "+quoted(values[name], indent+"    "))
		}
	case reflect.Struct:
		begins, nothing, lines = " ", " {}", said(value, indent+"  ")
	default:
		return " " + fmt.Sprint(value)
	}
	if lines == nil {
		return nothing
	}
	return begins + strings.Join(lines, "\n"+indent+"  ")
}

// quoted is a text of any kind. One of several lines has them below each other as they are, with
// this indent, so that a comparison of two files says which of them is another.
func quoted(text, indent string) string {
	if !strings.Contains(text, "\n") || !utf8.ValidString(text) || strings.ContainsFunc(text, hidden) {
		return onOneLine(text)
	}
	head := "|"
	if strings.ContainsAny(text[:1], " \t\n") {
		head += "2" // How far the lines are in cannot be seen from the first one then.
	}
	if !strings.HasSuffix(text, "\n") {
		head += "-"
	} else if text = text[:len(text)-1]; text == "" || strings.HasSuffix(text, "\n") {
		head += "+"
	}
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		if line != "" {
			lines[i] = indent + line
		}
	}
	return head + "\n" + strings.Join(lines, "\n")
}

// onOneLine is a text on a line, in quotes where it would be something else without.
func onOneLine(text string) string {
	if !utf8.ValidString(text) {
		return "!!binary " + base64.StdEncoding.EncodeToString([]byte(text))
	}
	line, err := yaml.Marshal(text)
	if err != nil || text == "<<" || strings.ContainsFunc(text, func(r rune) bool { return r == '\n' || hidden(r) }) {
		return strconv.Quote(text)
	}
	return strings.TrimSuffix(string(line), "\n")
}

// hidden is what cannot be seen in a text, or ends a line of it that is not meant to end there.
func hidden(r rune) bool {
	return unicode.IsControl(r) && r != '\n' && r != '\t' || strings.ContainsRune("\u2028\u2029\ufeff\ufffe\uffff", r)
}
