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
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// The engine goes into itself for whatever is inside something else, and a program that has
// no more room for that ends at once, with all machines that are being installed. A few
// hundred kilobytes of brackets are enough. So a template is read here first, by something
// that does not. No answer file comes near these.
const (
	longestTag = 16 << 10
	deepest    = 64
)

// tag is what a template has besides text: {{ a value }}, {% an order %} or {# a remark #}.
type tag struct {
	kind  byte   // the second byte of it
	at    int    // where it begins, once it is read, in what the engine reads
	line  int    // and in which line
	first bool   // There is nothing before it on its line but blanks.
	text  string // all of it
	word  string // which order it is
	about string // what comes after the word, or the value

	snippet  string // the one that it includes
	optional bool   // and that it does without
}

var (
	endOf = map[byte]string{'{': "}}", '%': "%}", '#': "#}"}
	order = regexp.MustCompile(`^(\w*)\s*((?s).*)$`)
	each  = regexp.MustCompile(`^[A-Za-z_]\w*(\s*,\s*[A-Za-z_]\w*)?\s+in\s+\S`)
	name  = regexp.MustCompile(`^[A-Za-z_]\w*(\.\w+|\[[^\[\]]+\])*\s*(=|$)`)
	quote = regexp.MustCompile(`^(?:"([^"]+)"|'([^']+)')(\s+ignore\s+missing)?(?:\s+with(?:out)?\s+context)?$`)
	raw   = regexp.MustCompile(`\{%[-+]?\s*endraw\b`)
)

// Include is a snippet that a template is to have in a place of its own.
type Include struct {
	Name     string
	Line     int
	Optional bool // It is filled in without the snippet too, where that is not there.
}

// Includes is what a template includes, from its beginning to its end or its first mistake.
func Includes(body string) []Include {
	tags, _ := readTags(body)
	var all []Include
	for _, t := range tags {
		if t.snippet != "" {
			all = append(all, Include{Name: t.snippet, Line: t.line, Optional: t.optional})
		}
	}
	return all
}

// readTags finds the tags of a template, and what is wrong with how they are put together.
// With a mistake come those before it.
func readTags(body string) ([]tag, *Mistake) {
	if len(body) > room {
		return nil, &Mistake{Why: fmt.Sprintf("This is longer than %d KB, which no installer reads.", room>>10)}
	}
	var tags []tag
	var open nesting
	line, first := 1, true
	pass := func(text string) {
		line += strings.Count(text, "\n")
		if end := strings.LastIndexByte(text, '\n'); end >= 0 {
			first, text = true, text[end+1:]
		}
		first = first && strings.TrimLeft(text, " \t") == ""
	}
	for at := 0; ; {
		length := strings.IndexByte(body[at:], '{')
		if length < 0 || at+length+1 == len(body) {
			return tags, open.end()
		}
		pass(body[at : at+length])
		at += length
		if endOf[body[at+1]] == "" {
			pass("{")
			at++
			continue
		}

		found := tag{kind: body[at+1], at: at, line: line, first: first}
		length, why := measure(body[at:])
		if why == "" {
			found.text = body[at : at+length]
			why = found.read()
		}
		if why == "" {
			why = open.take(found)
		}
		if why != "" {
			return tags, &Mistake{Line: line, Why: why}
		}
		tags = append(tags, found)
		pass(found.text)
		at += length

		if found.word == "raw" { // Nothing in it is a tag.
			end := raw.FindStringIndex(body[at:])
			if end == nil {
				return tags, open.end()
			}
			pass(body[at : at+end[0]])
			at += end[0]
		}
	}
}

// forEngine is the template with a + in each tag that has something before it on its line.
// The engine takes the blanks away in front of any other, wherever it is, and only those that
// a line begins with are to go: {{ a }} {% if b %}{{ b }}{% endif %} has a blank in it.
func forEngine(body string, tags []tag) string {
	var out strings.Builder
	done := 0
	for i, t := range tags {
		tags[i].at = out.Len() + t.at - done
		if !t.first && t.kind != '{' && !strings.ContainsAny(t.text[2:3], "-+") {
			out.WriteString(body[done:t.at+2] + "+")
			done = t.at + 2
		}
	}
	return out.String() + body[done:]
}

// measure is how long the tag is that a text begins with, or what is wrong inside of it.
func measure(text string) (length int, why string) {
	kind, end := text[1], endOf[text[1]]
	never := fmt.Sprintf("This {%c never ends. It needs a %s.", kind, end)
	if kind == '#' {
		if length = strings.Index(text[2:], end); length < 0 {
			return 0, never
		}
		return 2 + length + 2, ""
	}

	quoted := 0         // where the quote begins that this is in
	var brackets []byte // what closes those that are open
	broken := func(at int, why string, args ...any) (int, string) {
		if strings.Contains(text[:at], "\n") {
			return 0, never // It went on into what comes after it.
		}
		return 0, fmt.Sprintf(why, args...)
	}
	for i := 2; i < min(len(text), longestTag); i++ {
		c, last := text[i], len(brackets)-1
		switch {
		case quoted > 0:
			if c == text[quoted] && text[i-1] != '\\' {
				quoted = 0
			}
		case last < 0 && strings.HasPrefix(text[i:], end):
			return i + 2, ""
		case c == '"' || c == '\'':
			quoted = i
		case c == '(' || c == '[' || c == '{':
			if len(brackets) == deepest {
				return broken(i, "More than %d brackets are inside each other here.", deepest)
			}
			brackets = append(brackets, map[byte]byte{'(': ')', '[': ']', '{': '}'}[c])
		case last < 0 && (c == ')' || c == ']'):
			return broken(i, "There is a “%c” too many here.", c)
		case last < 0 && (c == '}' || strings.HasPrefix(text[i:], "%}")):
			return 0, never // It ends as something else does, or by half.
		case last >= 0 && c == brackets[last]:
			brackets = brackets[:last]
		case c == ')' || c == ']' || c == '}' || strings.HasPrefix(text[i:], "%}"):
			return broken(i, "There is a “%c” missing here.", brackets[last])
		}
	}
	if len(text) > longestTag {
		return broken(longestTag, "This tag is longer than %d KB.", longestTag>>10)
	}
	if line, _, _ := strings.Cut(text, "\n"); quoted > 0 && quoted < len(line) && strings.Contains(line[quoted:], end) {
		return 0, fmt.Sprintf("There is a “%c” missing here.", text[quoted])
	}
	return 0, never
}

// instead is what the orders are that people know from elsewhere and that are not here.
var instead = map[string]string{
	"block": "a snippet does the same", "call": "a snippet does the same", "macro": "a snippet does the same",
	"extends": "include a snippet", "from": "include a snippet", "import": "include a snippet",
	"elseif": "it is called {% elif %}", "elsif": "it is called {% elif %}", "trans": "there is only one language",
}

// read takes a tag apart.
func (t *tag) read() (why string) {
	if t.kind == '#' {
		return ""
	}
	inside := strings.TrimSpace(strings.Trim(t.text[2:len(t.text)-2], "-+"))
	if t.kind == '{' {
		if t.about = inside; inside == "" {
			return "There is nothing in this {{ }}."
		}
		return ""
	}

	parts := order.FindStringSubmatch(inside)
	t.word, t.about = parts[1], parts[2]
	block, ends := strings.CutPrefix(t.word, "end")
	switch {
	case t.word == "":
		return "There is nothing in this {% %}."
	case instead[t.word] != "":
		return fmt.Sprintf("{%% %s %%} can’t be used here: %s.", t.word, instead[t.word])
	case ends && !slices.Contains(blocks, block), !ends && !slices.Contains(append([]string{"else", "elif"}, orders...), t.word):
		return fmt.Sprintf("{%% %s %%} is nothing that a template can say.", t.word)
	case t.about == "" && slices.Contains([]string{"if", "elif", "for", "set", "filter", "do"}, t.word):
		return fmt.Sprintf("{%% %s %%} needs to say more.", t.word)
	case t.word == "else" && t.about != "":
		return "{% else %} says nothing more. With a condition it is {% elif %}."
	case ends && t.about != "":
		return fmt.Sprintf("{%% %s %%} says nothing more.", t.word)
	case t.word == "for" && !each.MatchString(t.about):
		return "A loop is written like this: {% for name in names %}."
	case t.word == "for" && strings.HasSuffix(t.about, " recursive"):
		return "A loop can’t go through itself here."
	case t.word == "set" && !name.MatchString(t.about):
		return "A value is given a name like this: {% set name = value %}."
	case t.word == "include":
		quoted := quote.FindStringSubmatch(t.about)
		if quoted == nil {
			return "{% include %} needs the name of a snippet in quotes."
		}
		t.snippet, t.optional = quoted[1]+quoted[2], quoted[3] != ""
	}
	return ""
}

// blocks are the orders that go on until they are ended.
var blocks = []string{"autoescape", "filter", "for", "if", "raw", "set", "with"}

// nesting is the tags that have not been ended yet, the innermost last.
type nesting []opened

type opened struct {
	tag
	otherwise bool // Its {% else %} was there.
}

// take goes on to the next tag.
func (n *nesting) take(t tag) (why string) {
	last := &opened{}
	if len(*n) > 0 {
		last = &(*n)[len(*n)-1]
	}
	word, ends := strings.CutPrefix(t.word, "end")
	switch {
	case ends && last.word == word:
		*n = (*n)[:len(*n)-1]
	case ends && last.word != "":
		return fmt.Sprintf("{%% %s %%} comes too early. The {%% %s %%} in line %d has to be ended first.", t.word, last.word, last.line)
	case ends:
		return fmt.Sprintf("{%% %s %%} ends nothing that has begun.", t.word)
	case t.word == "else" && last.word != "if" && last.word != "for", t.word == "elif" && last.word != "if":
		return fmt.Sprintf("{%% %s %%} belongs to no {%% if %%}.", t.word)
	case last.otherwise && (t.word == "else" || t.word == "elif"):
		return fmt.Sprintf("{%% %s %%} comes after the {%% else %%} of the {%% %s %%} in line %d.", t.word, last.word, last.line)
	case t.word == "else":
		last.otherwise = true
	case (t.word == "break" || t.word == "continue") && !slices.ContainsFunc(*n, func(o opened) bool { return o.word == "for" }):
		return fmt.Sprintf("{%% %s %%} belongs to no {%% for %%}.", t.word)
	case t.word == "set" && name.FindStringSubmatch(t.about)[2] == "=":
		// It is all said in the one tag.
	case slices.Contains(blocks, t.word):
		if len(*n) == deepest {
			return fmt.Sprintf("More than %d tags are inside each other here.", deepest)
		}
		*n = append(*n, opened{tag: t})
	}
	return ""
}

// end is where the template ends.
func (n nesting) end() *Mistake {
	if len(n) == 0 {
		return nil
	}
	last := n[len(n)-1]
	return &Mistake{Line: last.line, Why: fmt.Sprintf("This {%% %s %%} never ends. It needs an {%% end%s %%}.", last.word, last.word)}
}
