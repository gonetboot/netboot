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
	"strings"
)

// read makes a tree of a text, by the syntax of its format.
func read(syntax, source string) *text {
	t := scan(source)
	switch syntax {
	case "xml":
		t.readXML()
	case "yaml":
		t.readYAML()
	case "json":
		t.readJSON()
	case "kickstart":
		t.readLines(command, sections)
	default:
		t.readLines(question, nil)
	}
	return t
}

// ---- lines: a preseed and a kickstart -----------------------------------------------------

var (
	question = regexp.MustCompile(`^\S+[ \t]+(\S+)`) // d-i time/zone string UTC
	command  = regexp.MustCompile(`^(\S+)`)          // timezone UTC --utc

	// sections are what a kickstart ends with %end. Anything else that begins with % is a
	// command, such as %include.
	sections = map[string]bool{
		"%packages": true, "%pre": true, "%pre-install": true, "%post": true, "%onerror": true,
		"%traceback": true, "%addon": true, "%anaconda": true, "%certificate": true,
	}
)

// readLines makes a list of what is said on each line. A section of a kickstart is one thing,
// and what it holds is not looked into.
func (t *text) readLines(name *regexp.Regexp, sections map[string]bool) {
	var n, section *node
	goesOn := false // on the next line, after a backslash
	at := 0
	for line := range strings.SplitSeq(t.plain, "\n") {
		body := strings.TrimSpace(line)
		start := at + strings.Index(line, body)
		end := start + len(body)
		onlyTags := body == "" && strings.TrimSpace(t.source[at:at+len(line)]) != ""
		at += len(line) + 1

		word := command.FindString(body)
		switch {
		case goesOn && onlyTags:
			// Such a line is not there any more once the file is filled in.
		case body == "":
			goesOn = false
		case goesOn:
			n.end, goesOn = end, strings.HasSuffix(body, `\`)
		case section != nil && !sections[word]:
			section.end = end
			if word == "%end" {
				section.from, section = end, nil
			}
		case body[0] == '#':
			t.comments = append(t.comments, span{start, end})
		default:
			key := word
			if found := name.FindStringSubmatch(body); found != nil {
				key = found[1]
			}
			n, section = t.add(t.root, key, start, end), nil
			if sections[word] {
				section = n
			} else {
				goesOn = strings.HasSuffix(body, `\`)
			}
		}
	}
}

// ---- YAML ---------------------------------------------------------------------------------

var (
	yamlKey = regexp.MustCompile(`^("(?:[^"\\]|\\.)*"|'[^']*'|[^\s#'"\[\]{},&*!|>%@` + "`" +
		`-][^:#]*?|-[^\s:#][^:#]*?)\s*:(?:\s+(.*))?$`)
	yamlText  = regexp.MustCompile(`^(?:[&!]\S*\s+)*[|>]`)      // what follows is text, however it looks
	yamlEmpty = regexp.MustCompile(`^(?:[&!]\S*\s*)*(?:#.*)?$`) // what follows is what the key holds
)

// readYAML makes a tree of keys and of things in lists, by how far in each begins.
func (t *text) readYAML() {
	type level struct {
		*node
		in   int
		item bool
	}
	open := []level{{node: t.root, in: -1}}
	written := -1 // how far in the key is whose text this is
	at := 0
	for line := range strings.SplitSeq(t.plain, "\n") {
		body := strings.TrimSpace(line)
		start := at + strings.Index(line, body)
		end := start + len(body)
		at += len(line) + 1
		if body == "" {
			continue
		}
		// Counted from a tag as well, because a tag and what is before it are taken away.
		in := start - 1 - strings.LastIndexFunc(t.source[:start], func(r rune) bool { return r != ' ' })

		switch {
		case in > written && written >= 0:
			body = ""
		case body[0] == '#':
			t.comments = append(t.comments, span{start, end})
			continue
		default:
			written = -1
		}
		for body != "" {
			item := body == "-" || strings.HasPrefix(body, "- ")
			key := yamlKey.FindStringSubmatchIndex(body)
			for {
				// A list may stand under its key without being further in.
				top := open[len(open)-1]
				beside := top.in == in && (item && top.item || !item && key != nil)
				if top.in <= in && !beside {
					break
				}
				open = open[:len(open)-1]
			}
			up := open[len(open)-1].node
			switch {
			case len(open) > deepest:
			case item:
				n := t.add(up, "", start, end)
				n.from = start
				open = append(open, level{n, in, true})
				value := strings.TrimLeft(body[1:], " ")
				if yamlText.MatchString(value) {
					written, value = in, ""
				}
				start, in, body = start+len(body)-len(value), in+len(body)-len(value), value
				continue
			case key != nil:
				name := strings.Trim(t.source[start+key[2]:start+key[3]], `"'`)
				n := t.add(up, name, start, end)
				open = append(open, level{n, in, false})
				value := ""
				if key[4] >= 0 {
					value = body[key[4]:key[5]]
				}
				if yamlText.MatchString(value) {
					written = in
				} else if yamlEmpty.MatchString(value) {
					n.from = end
				}
			}
			break
		}
		for _, l := range open[1:] {
			l.end = end
		}
	}
}

// ---- XML ----------------------------------------------------------------------------------

var (
	// A comment, CDATA, a declaration, the end of an element or the beginning of one. What is
	// not closed goes on to the end.
	xmlTag = regexp.MustCompile(`(?s)<!--.*?(?:-->|\z)|<!\[CDATA\[.*?(?:\]\]>|\z)|<\?.*?(?:\?>|\z)` +
		`|</([^\s<>]+)\s*>|<([^\s<>/!?"'][^\s<>/"']*)((?:[^<>"']|"[^"<]*"|'[^'<]*')*)>`)
	xmlName = regexp.MustCompile(`\s(name|pass)\s*=\s*(?:"([^"]*)"|'([^']*)')`)
)

// readXML makes a tree of elements. One of several that only differ in what they are for is
// told apart by its attribute, as in settings[pass=specialize].
func (t *text) readXML() {
	in, depth := t.root, 0
	for _, m := range xmlTag.FindAllStringSubmatchIndex(t.plain, -1) {
		start, end := m[0], m[1]
		switch {
		case m[4] >= 0 && depth < deepest:
			key := t.source[m[4]:m[5]]
			if a := xmlName.FindStringSubmatchIndex(t.plain[m[6]:m[7]]); a != nil {
				value := a[4:6]
				if a[4] < 0 {
					value = a[6:8]
				}
				key += "[" + t.source[m[6]+a[2]:m[6]+a[3]] + "=" + t.source[m[6]+value[0]:m[6]+value[1]] + "]"
			}
			if n := t.add(in, key, start, end); t.plain[end-2] != '/' {
				n.from, in, depth = end, n, depth+1
			}
		case m[2] >= 0:
			n := in
			for n != t.root && element(n.key) != t.source[m[2]:m[3]] {
				n = n.up
			}
			if n == t.root {
				continue
			}
			// One in it that has no end of its own ends here too.
			for in != n {
				in.end, in, depth = start, in.up, depth-1
			}
			n.end, in, depth = end, n.up, depth-1
		case strings.HasPrefix(t.plain[start:end], "<!--"):
			t.comments = append(t.comments, span{start, end})
		}
	}
	for ; in != t.root; in = in.up {
		in.end = len(t.plain)
	}
}

// element is the name in a step such as settings[pass=specialize].
func element(step string) string {
	name, _, _ := strings.Cut(step, "[")
	return name
}

// opening is what the tag of an element has in it, for such a step.
func opening(step string) string {
	name := element(step)
	if attribute, value, any := strings.Cut(strings.Trim(step[len(name):], "[]"), "="); any {
		return name + " " + attribute + `="` + value + `"`
	}
	return name
}

// ---- JSON ---------------------------------------------------------------------------------

// jsonText is something in quotes, or all that is left where nothing ends it. If that were not
// one, the rest of the text would be looked through again from each quote in it.
const jsonText = `"(?:[^"\\]|\\.)*(?:"|\\?\z)`

var jsonToken = regexp.MustCompile(`(?s)` + jsonText + `|[{}\[\],:]|[^\s{}\[\],:"]+`)

// readJSON makes a tree of members and of things in lists. The root is the object that holds
// everything, and nothing can be put into a text that has none.
func (t *text) readJSON() {
	in := t.root
	in.from = -1
	var begun *node
	for _, m := range jsonToken.FindAllStringIndex(t.plain, -1) {
		start, end := m[0], m[1]
		first := t.plain[start]
		opens, closes := first == '{' || first == '[', first == '}' || first == ']'
		switch {
		case t.root.from < 0:
			if first != '{' {
				return
			}
			t.root.start, t.root.from = start, end
		case first == ',':
			begun = nil
		case first == ':':
		case closes && in == t.root:
			in.end = end
			return
		case closes:
			in.end, begun, in = end, in, in.up
		default:
			if begun == nil {
				key := ""
				if first == '"' && t.plain[in.from-1] == '{' {
					key = strings.Trim(t.source[start:end], `"`)
				}
				begun = t.add(in, key, start, end)
			}
			begun.end = end
			if opens {
				begun.from, in, begun = end, begun, nil
			}
		}
	}
	for ; in != t.root; in = in.up {
		in.end = len(t.plain)
	}
}
