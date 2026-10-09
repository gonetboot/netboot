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

// Package names is what people call things here, and what they say about them: machines,
// groups, networks and what they boot.
package names

import (
	"cmp"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/gonetboot/netboot/apierr"
)

const (
	// longest is how many characters a name may have, which is what its column holds.
	longest = 255
	// longestComment is a few pages, which is more than anybody wants to read here.
	longestComment = 4000
)

// Clean is a name as it is kept, and says what is wrong with one that cannot be. It is theirs
// to choose, spaces and all: only a line's end would end a line of a boot script as well.
func Clean(wrong apierr.Fields, field, name string) string {
	name = strings.TrimSpace(name)
	switch {
	case name == "":
		wrong.Add(field, "It needs a name.")
	case utf8.RuneCountInString(name) > longest:
		wrong.Add(field, "A name may have %d characters at most.", longest)
	case !utf8.ValidString(name) || strings.ContainsFunc(name, unicode.IsControl):
		wrong.Add(field, "This has a character in it that cannot be seen.")
	}
	return name
}

// Comment is what somebody wants to say about something, as it is kept.
func Comment(wrong apierr.Fields, field, text string) string {
	text = strings.TrimSpace(strings.ReplaceAll(text, "\r\n", "\n"))
	switch {
	case utf8.RuneCountInString(text) > longestComment:
		wrong.Add(field, "This may have %d characters at most.", longestComment)
	case !utf8.ValidString(text) || strings.ContainsFunc(text, unseen):
		wrong.Add(field, "This has a character in it that cannot be seen.")
	}
	return text
}

// Some is names as a sentence has them: all of a few, and of more how many more there are.
func Some(all []string) string {
	const few = 4
	last := len(all) - 1
	switch {
	case last < 1:
		return strings.Join(all, "")
	case last < few:
		return strings.Join(all[:last], ", ") + " and " + all[last]
	default:
		return fmt.Sprintf("%s and %d more", strings.Join(all[:few-1], ", "), len(all)-few+1)
	}
}

// The is things of a kind by their names, in the middle of a sentence: the groups Web servers and
// Databases.
func The(kind string, all []string) string {
	if entry, isOne := strings.CutSuffix(kind, "y"); isOne && len(all) > 1 {
		kind = entry + "ies"
	} else if len(all) > 1 {
		kind += "s"
	}
	return "the " + kind + " " + Some(all)
}

func unseen(r rune) bool { return unicode.IsControl(r) && r != '\n' && r != '\t' }

// Slug is a name for where not every character will do: a path, a hostname, a file. Debian 13
// is debian-13. It is empty for a name that has nothing in it to keep.
func Slug(name string) string {
	var slug strings.Builder
	gap := false
	for _, r := range strings.ToLower(name) {
		if (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '.' && r != '_' {
			gap = true
			continue
		}
		if gap && slug.Len() > 0 {
			slug.WriteByte('-')
		}
		gap = false
		slug.WriteRune(r)
	}
	return strings.Trim(slug.String(), "-._")
}

// Compare puts names in the order that people do: web2 comes before web10, and Web servers
// beside web01.
func Compare(a, b string) int {
	if order := compare(strings.ToLower(a), strings.ToLower(b)); order != 0 {
		return order
	}
	return cmp.Compare(a, b)
}

func compare(a, b string) int {
	for a != "" && b != "" {
		m, n := digits(a), digits(b)
		if m == 0 || n == 0 {
			if a[0] != b[0] {
				return cmp.Compare(a[0], b[0])
			}
			a, b = a[1:], b[1:]
			continue
		}
		// Of two numbers the longer one is larger, once the zeros before them are gone.
		x, y := strings.TrimLeft(a[:m], "0"), strings.TrimLeft(b[:n], "0")
		if order := cmp.Or(cmp.Compare(len(x), len(y)), cmp.Compare(x, y)); order != 0 {
			return order
		}
		a, b = a[m:], b[n:]
	}
	return cmp.Compare(len(a), len(b))
}

// digits is how many digits a text begins with.
func digits(text string) int {
	n := 0
	for n < len(text) && text[n] >= '0' && text[n] <= '9' {
		n++
	}
	return n
}
