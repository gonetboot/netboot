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

package directives

import (
	"html"
	"strings"
	"unicode"
	"unicode/utf8"
)

// split cuts a list into its names. There are blanks or line breaks between them, and commas too if
// those are not a part of a name. What is in a tag does not count, nor does what stands between
// {% if … %} and its end: that is one name, whatever it comes to for a machine.
func split(source string, commas bool) []string {
	var all []string
	begun := -1
	end := func(at int) {
		if begun >= 0 {
			all, begun = append(all, source[begun:at]), -1
		}
	}
	held := atoms(source)
	for at := 0; at < len(source); {
		if len(held) > 0 && held[0].start == at {
			if held[0].apart {
				end(at)
			}
			if begun < 0 {
				begun = at
			}
			at, held = held[0].end, held[1:]
			continue
		}
		letter, size := utf8.DecodeRuneInString(source[at:])
		switch {
		case letter == ',' && commas || unicode.IsSpace(letter):
			end(at)
		case begun < 0:
			begun = at
		}
		at += size
	}
	end(len(source))
	return all
}

// joined is names with something between them, but for one that brings that along itself, as in
// curl{% if packages %} {{ packages }}{% endif %}.
func joined(names []string, between string) string {
	var out strings.Builder
	for i, name := range names {
		if held := atoms(name); i > 0 && (len(held) == 0 || held[0].start > 0 || !held[0].apart) {
			out.WriteString(between)
		}
		out.WriteString(name)
	}
	return out.String()
}

// atom is a part of a text that is not looked into: a tag, or all that a condition is about.
type atom struct {
	span
	apart bool // whether it begins with what is between two names
}

// atoms are all of those that are in no other.
func atoms(source string) []atom {
	t := scan(source)
	var all []atom
	blocks := t.blocks
	at := 0
	for _, tag := range t.tags {
		if tag.start < at {
			continue
		}
		for len(blocks) > 0 && blocks[0].start < tag.start {
			blocks = blocks[1:]
		}
		one := atom{span: tag.span}
		if len(blocks) > 0 && blocks[0].start == tag.start {
			one = atom{blocks[0].span, strings.ContainsAny(source[tag.end:tag.end+1], " \t,")}
		}
		all, at = append(all, one), one.end
	}
	return all
}

// escaped is a text as XML has it. What is in a tag is not for XML but for whoever fills it in.
func escaped(source string) string {
	var out strings.Builder
	at := 0
	for _, tag := range findTags(source) {
		out.WriteString(html.EscapeString(source[at:tag.start]))
		out.WriteString(source[tag.start:tag.end])
		at = tag.end
	}
	out.WriteString(html.EscapeString(source[at:]))
	return out.String()
}

// unescaped is the text that XML has like this.
func unescaped(source string) string {
	var out strings.Builder
	at := 0
	for _, tag := range findTags(source) {
		out.WriteString(html.UnescapeString(source[at:tag.start]))
		out.WriteString(source[tag.start:tag.end])
		at = tag.end
	}
	out.WriteString(html.UnescapeString(source[at:]))
	return out.String()
}
