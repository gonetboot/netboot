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
	"regexp"
	"slices"
	"sort"
	"strings"
)

// text is a template, read as the format it is written in. Its own tags are blanked first, a
// byte for a byte, so that a place in what is left is the same place in the source.
type text struct {
	source string
	plain  string
	starts []int // where each line begins
	tags   []tag // in the order they begin, as blocks and nodes are
	blocks []*block

	root     *node
	all      []*node // without the root
	comments []span
}

// span is a part of a text, from its first byte to after its last.
type span struct{ start, end int }

// tag is {{ an expression }}, {# a comment #} or {% a word and more %}.
type tag struct {
	span
	kind byte   // the second byte of it
	word string // the first word of a {% %}
}

// block is what a tag has between itself and its end, such as {% if … %} and {% endif %}.
type block struct {
	span         // with both tags
	word  string // of its tag
	other int    // where its first {% else %} is, if it has one
	outer *block
}

// node is one thing a file says: an answer, a command, an element, a key, a thing in a list.
type node struct {
	span
	key  string // its name. A thing in a list of YAML or JSON has none
	from int    // where what it holds begins, or -1 when nothing can be put into it
	up   *node
	kids []*node
}

// deepest is how far blocks and elements are followed into each other. Nobody writes a file
// like that, and one that somebody makes up is not to keep the server busy.
const deepest = 64

// unknown is what each byte of an expression is blanked with. What it comes to is not known
// here, only that something is there.
const unknown = "\x00"

// scan reads the tags of a template.
func scan(source string) *text {
	t := &text{source: source, starts: make([]int, 1, strings.Count(source, "\n")+1), root: &node{end: len(source)}}
	for i := range len(source) {
		if source[i] == '\n' {
			t.starts = append(t.starts, i+1)
		}
	}
	t.tags = findTags(source)
	t.blocks = pair(t.tags)

	plain := []byte(strings.ReplaceAll(source, "\r", " "))
	for _, tag := range t.tags {
		with := " "
		if tag.kind == '{' {
			with = unknown
		}
		for i := tag.start; i < tag.end; i++ {
			plain[i] = with[0]
		}
	}
	for _, b := range t.blocks {
		// A filter makes one value of what is in it, so to the format it is all on one line.
		if b.word == "filter" {
			for i := b.start; i < b.end; i++ {
				if plain[i] == '\n' {
					plain[i] = ' '
				}
			}
		}
	}
	t.plain = string(plain)
	return t
}

var (
	closers = map[byte]string{'{': "}}", '%': "%}", '#': "#}"}
	tagWord = regexp.MustCompile(`^\{%[-+]?\s*(\w+)`)
	endRaw  = regexp.MustCompile(`\{%[-+]?\s*endraw\s*[-+]?%\}`)
)

func findTags(source string) []tag {
	var tags []tag
	missing := map[string]bool{} // what no tag ends with from here on, so that nobody looks again
	for at := 0; ; {
		next := strings.IndexByte(source[at:], '{')
		if next < 0 || at+next+1 == len(source) {
			return tags
		}
		start := at + next
		at = start + 1
		kind := source[at]
		closer := closers[kind]
		if closer == "" || missing[closer] {
			continue
		}
		length := strings.Index(source[start+2:], closer)
		if length < 0 {
			missing[closer] = true
			continue
		}
		at = start + 2 + length + 2
		found := tag{span: span{start, at}, kind: kind}
		if word := tagWord.FindStringSubmatch(source[start:at]); word != nil {
			found.word = word[1]
		}
		tags = append(tags, found)
		if found.word == "raw" { // Nothing in it is a tag.
			end := endRaw.FindStringIndex(source[at:])
			if end == nil {
				return tags
			}
			at += end[0]
		}
	}
}

var paired = []string{"if", "for", "filter", "raw", "with", "macro", "call", "block", "autoescape"}

// pair finds the blocks that tags make. A tag whose end is not there has nothing in it.
func pair(tags []tag) []*block {
	var all, open []*block
	for _, tag := range tags {
		last := len(open) - 1
		word, ends := strings.CutPrefix(tag.word, "end")
		switch {
		case slices.Contains(paired, tag.word) && len(open) < deepest:
			b := &block{start: tag.start, word: tag.word}
			if last >= 0 {
				b.outer = open[last]
			}
			all, open = append(all, b), append(open, b)
		case (tag.word == "else" || tag.word == "elif") && last >= 0 && open[last].other == 0:
			open[last].other = tag.start
		case ends:
			for i, b := range slices.Backward(open) {
				if b.word == word {
					b.end, open = tag.end, open[:i]
					break
				}
			}
		}
	}
	for _, b := range all {
		for b.outer != nil && b.outer.end == 0 {
			b.outer = b.outer.outer
		}
	}
	return slices.DeleteFunc(all, func(b *block) bool { return b.end == 0 })
}

func (t *text) add(up *node, key string, start, end int) *node {
	n := &node{span: span{start, end}, key: key, from: -1, up: up}
	up.kids, t.all = append(up.kids, n), append(t.all, n)
	return n
}

// line is the number of the line that a place is on, from 1.
func (t *text) line(at int) int { return sort.SearchInts(t.starts, at+1) }

// blank is whether a line is empty. There is nothing before the first and after the last,
// which is as good.
func (t *text) blank(line int) bool {
	if line < 1 || line > len(t.starts) {
		return true
	}
	return strings.TrimSpace(t.on(line)) == ""
}

// on is what is on a line.
func (t *text) on(line int) string {
	rest, _, _ := strings.Cut(t.source[t.starts[line-1]:], "\n")
	return rest
}

// joins is whether the line that ends here takes the next one with it. A tag at the end of a
// line takes the line break, unless it has a + for that or the line is nothing but tags.
func (t *text) joins(end int) bool {
	line := t.plain[strings.LastIndexByte(t.plain[:end], '\n')+1 : end]
	tag := t.source[max(0, end-3):end]
	return strings.TrimSpace(line) != "" && tag[0] != '+' && (strings.HasSuffix(tag, "%}") || strings.HasSuffix(tag, "#}"))
}

// around is the innermost block that a place is in.
func (t *text) around(at int) *block {
	i := sort.Search(len(t.blocks), func(i int) bool { return t.blocks[i].start >= at })
	if i == 0 {
		return nil
	}
	b := t.blocks[i-1]
	for b != nil && b.end <= at {
		b = b.outer
	}
	return b
}

// tag is what a block begins with, such as {% if packages %}.
func (t *text) tag(b *block) string {
	i := sort.Search(len(t.tags), func(i int) bool { return t.tags[i].start >= b.start })
	return t.source[t.tags[i].start:t.tags[i].end]
}

// held is the names of what is in a block, but not of what that holds.
func (t *text) held(b *block) []string {
	var names []string
	for i := sort.Search(len(t.all), func(i int) bool { return t.all[i].start >= b.start }); i < len(t.all) && t.all[i].start < b.end; i++ {
		if n := t.all[i]; n.up == t.root || n.up.start < b.start {
			names = append(names, n.key)
		}
	}
	return names
}

// sample is what a template may come out as: every condition is met, every loop is gone
// through once, snippets and macros say nothing, and what an expression comes to is unknown.
// With it comes where in the source each byte is from.
//
// The tags go the way they do when a file is made for a machine. One takes the blanks along
// that its line begins with and the line break after it, unless it has a +, and all the blanks
// there are if it has a -.
func (t *text) sample() (string, []int) {
	left := map[int]int{} // what is left out: from where, and up to where
	for _, b := range t.blocks {
		if b.word == "macro" {
			left[b.start] = b.end
		} else if b.other > 0 {
			left[b.other] = b.end
		}
	}

	out, from := make([]byte, 0, len(t.source)), make([]int, 0, len(t.source))
	begins := []int{0} // where its lines do
	full := 0          // where the last of it ends that is not blank
	put := func(c byte, at int) {
		out, from = append(out, c), append(from, at)
		if c == '\n' {
			begins = append(begins, len(out))
		} else if c != ' ' && c != '\t' && c != '\r' {
			full = len(out)
		}
	}
	cut := func(end int) {
		out, from = out[:end], from[:end]
		for begins[len(begins)-1] > end {
			begins = begins[:len(begins)-1]
		}
	}

	at := 0
	write := func(end int) {
		for ; at < end; at++ {
			if t.source[at] == '\n' {
				put(t.plain[at], at) // which has the lines of a filter in one
			} else {
				put(t.source[at], at)
			}
		}
	}
	for _, tag := range t.tags {
		if tag.start < at {
			continue
		}
		write(tag.start)
		line := begins[len(begins)-1]
		switch sign := t.source[tag.start+2]; {
		case sign == '-':
			cut(full)
		case sign != '+' && tag.kind != '{' && full <= line:
			cut(line)
		}
		if tag.kind == '{' {
			for range len(`"x"`) { // Room for the shortest value that JSON has.
				put(unknown[0], tag.start)
			}
		}
		if at = tag.end; left[tag.start] > 0 {
			at = left[tag.start]
		}
		switch sign := t.source[at-3]; {
		case sign == '-':
			at = len(t.source) - len(strings.TrimLeft(t.source[at:], " \t\r\n"))
		case sign != '+' && tag.kind != '{' && strings.HasPrefix(t.plain[at:], "\n"):
			at++
		}
	}
	write(len(t.source))
	return string(out), from
}
