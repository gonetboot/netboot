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
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"gopkg.in/yaml.v3"
)

// malformed is why no installer could read what a template comes out as, or nil. It goes by a
// sample, because what comes out for a machine is only known when one asks.
func (r *reading) malformed() *Problem {
	if strings.TrimSpace(r.source) == "" {
		return nil // Nobody has begun yet.
	}
	if at := strings.IndexAny(r.source, unknown+maybe); at >= 0 {
		return &Problem{Title: "This is not text", More: "It has a byte in it that no text has.", Line: r.line(at), Stops: true}
	}
	t := r.text
	var check func(string) (at int, why string)
	switch r.f.Syntax {
	case "xml":
		check = notXML
	case "yaml":
		check = notYAML
	case "json":
		if slices.ContainsFunc(r.tags, func(t tag) bool { return t.word == "include" }) {
			return nil // A snippet may bring its own commas, or need some.
		}
		check = notJSON
		t = scan(maybeComma.ReplaceAllStringFunc(r.source, func(tags string) string {
			return maybe + strings.Repeat(" ", len(tags)-1)
		}))
	default:
		return nil
	}

	sample, from := t.sample()
	at, why := check(sample)
	if why == "" {
		return nil
	}
	flaw := &Problem{Title: "This is not valid " + strings.ToUpper(r.f.Syntax), More: sentence(why), Stops: true}
	if at >= 0 && len(from) > 0 {
		flaw.Line = r.line(from[min(at, len(from)-1)])
	}
	return flaw
}

// sentence makes one of what a parser says.
func sentence(words string) string {
	letters := []rune(words)
	letters[0] = unicode.ToUpper(letters[0])
	return string(letters) + "."
}

// notXML is why a text is not XML, and where that shows.
func notXML(sample string) (int, string) {
	in := xml.NewDecoder(strings.NewReader(strings.ReplaceAll(sample, unknown, "x")))
	// Which letters it has does not matter here, only where the elements are.
	in.CharsetReader = func(_ string, all io.Reader) (io.Reader, error) { return all, nil }

	type element struct {
		name string
		at   int
	}
	var open []element
	any := false
	for {
		token, err := in.Token()
		at := max(0, int(in.InputOffset())-1)
		var wrong *xml.SyntaxError
		switch {
		case errors.Is(err, io.EOF) && !any:
			return -1, "there is no element in it"
		case errors.Is(err, io.EOF):
			return 0, ""
		case errors.As(err, &wrong) && wrong.Msg == "unexpected EOF" && len(open) > 0:
			last := open[len(open)-1]
			return last.at, fmt.Sprintf("<%s> has no end", last.name)
		case errors.As(err, &wrong):
			return at, wrong.Msg
		case err != nil:
			return at, strings.TrimPrefix(err.Error(), "xml: ")
		}
		switch t := token.(type) {
		case xml.StartElement:
			if len(open) == 0 && any {
				return at, fmt.Sprintf("<%s> is outside the element that holds everything", t.Name.Local)
			}
			open, any = append(open, element{t.Name.Local, at}), true
		case xml.EndElement:
			open = open[:len(open)-1]
		case xml.CharData:
			if len(open) == 0 && strings.Trim(string(t), " \t\r\nx") != "" {
				return at, "there is text outside the element that holds everything"
			}
		}
	}
}

var (
	alone    = regexp.MustCompile(`(?m)^[ \t]*\x00[ \t\x00]*$`)
	yamlLine = regexp.MustCompile(`^yaml: (?:line (\d+): )?`)
)

// notYAML is why a text is not YAML, and where that shows. The parser names the line that
// what it was in began on, so the one it stopped at is looked for: the first without which it
// can read what comes before.
func notYAML(sample string) (int, string) {
	// An expression that has a line to itself may come to anything, and to nothing.
	sample = alone.ReplaceAllStringFunc(sample, func(line string) string { return strings.Repeat(" ", len(line)) })
	sample = strings.ReplaceAll(sample, unknown, "x")
	parse := func(text string) (int, error) {
		in := &lineReader{text: text}
		err := yaml.NewDecoder(in).Decode(&yaml.Node{})
		if errors.Is(err, io.EOF) {
			err = nil
		}
		return in.lines, err
	}
	got, err := parse(sample)
	if err == nil {
		return 0, ""
	}
	said := yamlLine.FindStringSubmatch(err.Error())
	lines := strings.SplitAfter(sample, "\n")
	before, _ := strconv.Atoi(said[1])           // Digits, or nothing at all.
	before = min(max(0, before-1), len(lines)-1) // To YAML a line can end with more than these do.
	for good := min(got, len(lines)-1); good > got-5 && good >= 0; good-- {
		if _, err := parse(strings.Join(lines[:good], "")); err == nil {
			before = good
			break
		}
	}
	at := len(strings.Join(lines[:before], ""))
	return at, strings.TrimPrefix(err.Error(), said[0])
}

// lineReader gives a line at a time, and counts them.
type lineReader struct {
	text  string
	lines int
}

func (r *lineReader) Read(into []byte) (int, error) {
	if r.text == "" {
		return 0, io.EOF
	}
	line := r.text[:min(len(r.text), len(into))]
	if end := strings.IndexByte(line, '\n'); end >= 0 {
		line = line[:end+1]
		r.lines++
	}
	r.text = r.text[len(line):]
	return copy(into, line), nil
}

// maybe stands for a comma that depends on something, which is how a template leaves out the
// one after the last thing in a list.
const maybe = "\x01"

var (
	maybeComma = regexp.MustCompile(`\{%[-+]?\s*if\b[^%]*%\}\s*,\s*\{%[-+]?\s*endif\s*[-+]?%\}|\{\{-?\s*["'],["']\s+if\b[^}]*\}\}`)
	noComma    = regexp.MustCompile(maybe + `(\s*[}\]])`)
	jsonWord   = regexp.MustCompile(`(?s)` + jsonText + `|[^\s{}\[\],:"` + maybe + `]+`)
)

// notJSON is why a text is not a JSON object, and where that shows.
func notJSON(sample string) (int, string) {
	sample = strings.ReplaceAll(noComma.ReplaceAllString(sample, " $1"), maybe, ",")
	sample = jsonWord.ReplaceAllStringFunc(sample, func(word string) string {
		if word[0] != '"' && strings.Contains(word, unknown) {
			return `"` + strings.Repeat("x", len(word)-2) + `"`
		}
		return strings.ReplaceAll(word, unknown, "x")
	})
	var object map[string]any
	err := json.Unmarshal([]byte(sample), &object)
	var wrong *json.SyntaxError
	switch {
	case err == nil:
		return 0, ""
	case errors.As(err, &wrong):
		return max(0, int(wrong.Offset)-1), err.Error()
	default:
		return 0, "it has to be an object, which begins with a {"
	}
}
