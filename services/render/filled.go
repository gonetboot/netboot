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

package render

import (
	"context"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

// Filled is a stretch of a file that a template had a tag for: a value of the machine, or a snippet.
type Filled struct {
	From, To int // in the file

	Line    int      // that the tag is on in the template
	Names   []string // of the values that have a say in it, as primary.ip_address, each once
	Snippet string
}

// Marks go round what is filled in, so that it can be found in what comes out. They are letters that
// nobody has given a meaning, and are never sent to anybody.
const (
	begins   = '\U000F0000' // and one more for each tag of a template
	ends     = '\U000FFFFD'
	mostTags = ends - begins
)

func isMark(r rune) bool { return r >= begins && r <= ends }

var marks = regexp.MustCompile("[\U000F0000-\U000FFFFD]")

// Trace says what of a file was filled in, which this template and these values came to. It does so by
// filling the template in once more, with marks in it. Where those make a difference to what comes
// out, as they do in what a filter counts the letters of, nothing is said.
func (r *Renderer) Trace(ctx context.Context, body string, values map[string]any, file string) []Filled {
	tags, mistake := readTags(body)
	if mistake != nil || len(tags) >= mostTags || marks.MatchString(file) {
		return nil
	}
	marked, err := r.Render(ctx, withMarks(body, tags), values)
	if err != nil || marks.ReplaceAllString(marked, "") != file {
		return nil
	}

	set := sets(tags)
	var all []Filled
	at := 0     // in the file
	inside := 0 // how many tags it is in, of which the outermost counts
	var filled Filled
	for _, letter := range marked {
		switch {
		case letter == ends:
			if inside--; inside == 0 && at > filled.From {
				filled.To = at
				all = append(all, filled)
			}
		case isMark(letter):
			if inside++; inside == 1 {
				t := tags[letter-begins]
				filled = Filled{From: at, Line: t.line, Snippet: t.snippet}
				if t.kind == '{' {
					filled.Names = set.names(t.about, nil)
				}
			}
		default:
			at += utf8.RuneLen(letter)
		}
	}
	return all
}

// withMarks is a template with marks round its values and snippets. Those that something else is made
// of first have none.
func withMarks(body string, tags []tag) string {
	var out strings.Builder
	done := 0
	held := 0 // how many blocks this is in whose text goes somewhere else than into the file
	var open []bool
	for i, t := range tags {
		block, end := strings.CutPrefix(t.word, "end")
		switch {
		case end:
			if last := len(open) - 1; last >= 0 {
				if open[last] {
					held--
				}
				open = open[:last]
			}
		case t.word == "set" && name.FindStringSubmatch(t.about)[2] == "=":
		case slices.Contains(blocks, block):
			holds := t.word == "set" || t.word == "filter" && t.about != "oneline"
			if open = append(open, holds); holds {
				held++
			}
		}
		if held > 0 || t.kind == '#' || t.kind == '%' && t.snippet == "" || strings.Contains(t.text[2:3]+t.text[len(t.text)-3:], "-") {
			continue
		}

		before, after := body[done:t.at], t.at+len(t.text)
		if t.kind == '%' { // The blanks before it go, and the line break after it.
			if t.first && t.text[2] != '+' {
				before = strings.TrimRight(before, " \t")
			}
			if strings.HasPrefix(body[after:], "\n") && t.text[len(t.text)-3] != '+' {
				after++
			}
		}
		out.WriteString(before)
		out.WriteRune(begins + rune(i)) //nolint:gosec // There are fewer of them than there are marks.
		out.WriteString(t.text)
		out.WriteRune(ends)
		done = after
	}
	return out.String() + body[done:]
}

// found is what a template gives a name itself, by that: what it is made of.
type found map[string]string

var (
	loop   = regexp.MustCompile(`(?s)^(\w+)(?:\s*,\s*(\w+))?\s+in\s+(.*)$`)
	value  = regexp.MustCompile(`(?s)^(\w+)\s*=\s*(.*)$`)
	quoted = regexp.MustCompile(`"(?:[^"\\]|\\.)*"|'(?:[^'\\]|\\.)*'`)
	called = regexp.MustCompile(`\|\s*\w+|\bis\s+(?:not\s+)?\w+|\w+\s*=[^=]`)
	named  = regexp.MustCompile(`(?:^|[^\w.])([A-Za-z_]\w*(?:\.\w+)*)(\s*\()?`)
	word   = []string{"and", "else", "false", "if", "in", "is", "none", "not", "or", "true", "False", "None", "True"}
)

func sets(tags []tag) found {
	all := found{}
	for _, t := range tags {
		switch t.word {
		case "for":
			if m := loop.FindStringSubmatch(t.about); m != nil {
				all[m[1]], all[m[2]] = m[3], m[3]
			}
		case "set":
			if m := value.FindStringSubmatch(t.about); m != nil {
				all[m[1]] = m[2]
			}
		}
	}
	return all
}

// names is whose values are in something that a tag says. For one that the template has made itself
// it is those that it was made of.
func (f found) names(about string, past []string) []string {
	about = called.ReplaceAllString(quoted.ReplaceAllString(about, `""`), ",")
	var all []string
	for _, m := range named.FindAllStringSubmatch(about, -1) {
		name := m[1]
		if m[2] != "" { // That is what it is asked to do, as in packages.split(" ").
			last := strings.LastIndexByte(name, '.')
			if last < 0 {
				continue
			}
			name = name[:last]
		}
		first, _, _ := strings.Cut(name, ".")
		of, ours := f[first]
		switch {
		case slices.Contains(word, first) || slices.Contains(past, first) || first == "loop":
		case ours:
			all = append(all, f.names(of, append(past, first))...)
		default:
			all = append(all, name)
		}
	}
	slices.Sort(all)
	return slices.Compact(all)
}
