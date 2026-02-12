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
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/nikolalohinski/gonja/v2/exec"
	"github.com/nikolalohinski/gonja/v2/parser"
)

// Mistake is what is wrong with a template, for whoever wrote it.
type Mistake struct {
	Snippet string // where it is, if that is not the template itself
	Line    int    // 0 when it is not known, or is no one line
	Why     string // a sentence
}

// Error is all of it, for people too.
func (m *Mistake) Error() string {
	switch {
	case m.Snippet != "" && m.Line > 0:
		return fmt.Sprintf("Line %d of the snippet “%s”: %s", m.Line, m.Snippet, m.Why)
	case m.Snippet != "":
		return fmt.Sprintf("In the snippet “%s”: %s", m.Snippet, m.Why)
	case m.Line > 0:
		return fmt.Sprintf("Line %d: %s", m.Line, m.Why)
	default:
		return m.Why
	}
}

var (
	tooSlow         = &Mistake{Why: fmt.Sprintf("It takes longer than %d seconds to fill in.", longest/time.Second)}
	tooLarge        = &Mistake{Why: fmt.Sprintf("What comes out of it is larger than %d MB, which no installer reads.", largest>>20)}
	tooManySnippets = &Mistake{Why: fmt.Sprintf("It includes snippets more than %d times.", mostSnippets)}
)

// unlessItPanics makes a mistake of a panic. The engine does that over some of what people
// write, and one of them must not stop the server.
func unlessItPanics(name string, err *error) {
	if cause := recover(); cause != nil {
		*err = &Mistake{Snippet: name, Why: plain(fmt.Sprint(cause))}
	}
}

// parse has the engine read a file whose tags are in order. If it cannot, one of them is
// wrong by itself, and that is the one to name: the engine does not always say which.
func (r *Renderer) parse(body string, tags []tag) *Mistake {
	err := r.reads(body)
	if err == nil {
		return nil
	}
	for _, t := range tags {
		if alone := t.alone(); alone != "" {
			if err := r.reads(alone); err != nil {
				return &Mistake{Line: t.line, Why: t.unreadable(err)}
			}
		}
	}
	return &Mistake{Why: plain(cause(err))}
}

func (r *Renderer) reads(body string) error {
	_, err := exec.NewTemplate("", r.config, source{&filling{read: map[string]*file{"": {body: body}}}, nil}, r.engine)
	return err
}

// alone is a template with nothing in it but one tag, and what that cannot be without. It is
// empty for a tag that has nothing in it to get wrong.
func (t tag) alone() string {
	switch {
	case t.kind == '#', t.word == "raw", t.word == "else", strings.HasPrefix(t.word, "end"):
		return ""
	case t.word == "elif":
		return "{% if x %}" + t.text + "{% endif %}"
	case t.word == "set" && name.FindStringSubmatch(t.about)[2] == "=":
		return t.text
	case slices.Contains(blocks, t.word):
		return t.text + "{% end" + t.word + " %}"
	default:
		return t.text
	}
}

// unreadable says what the engine cannot make of a tag.
func (t tag) unreadable(err error) string {
	text := short(t.text)
	if (t.word == "if" || t.word == "elif") && assigns.MatchString(t.about) {
		return fmt.Sprintf("“%s” can’t be read. Two things are compared with ==.", text)
	}
	var at *parser.SyntaxError
	if !errors.As(err, &at) || (at.Raw == "" && at.Line == 0) {
		return fmt.Sprintf("“%s” can’t be read. %s", text, plain(cause(err)))
	}
	near := strings.TrimSpace(unexpected.ReplaceAllString(at.Raw, "$1"))
	if near != "" && near != endOf[t.kind] {
		return fmt.Sprintf("“%s” can’t be read from “%s” on.", text, short(near))
	}
	return fmt.Sprintf("“%s” ends too early.", text)
}

var (
	assigns    = regexp.MustCompile(`[^=!<>]=[^=]`) // a = that is by itself
	unexpected = regexp.MustCompile(`^Unexpected "(.+)"$`)
)

// cause is the first thing that went wrong, without all that the engine puts around it.
func cause(err error) string {
	for errors.Unwrap(err) != nil {
		err = errors.Unwrap(err)
	}
	return err.Error()
}

// meanings is what the engine says of the usual mistakes, and what that is in plain words.
var meanings = []struct {
	said  *regexp.Regexp
	means string
}{
	{regexp.MustCompile(`^filter '(.+)' not found$`), "There is no filter called “$1”."},
	{regexp.MustCompile(`^test '(.+)' not found$`), "There is no test called “$1”."},
	{regexp.MustCompile(`^unknown method '([^']+)'.*$`), "There is no method called “$1”."},
	{regexp.MustCompile(`^(\S+) is not callable$`), "There is no function called “$1”."},
	{regexp.MustCompile(`^(\S+) is undefined$`), "There is nothing called “$1”."},
	{regexp.MustCompile(`^Unable to use (?:undefined|None) operand at .*Val='([^']*)'.*$`), "There is nothing in “$1” to work with."},
	{regexp.MustCompile(`^None is not iterable$`), "There is nothing here to go through."},
	{regexp.MustCompile(`(?i)^expected either a number, string, keyword or identifier\.?$`), "Something is missing at its end."},
	{regexp.MustCompile(`^runtime error: integer divide by zero$`), "Something is divided by 0."},
}

// plain is what the engine says in a sentence.
func plain(said string) string {
	for _, one := range meanings {
		if one.said.MatchString(said) {
			return one.said.ReplaceAllString(said, one.means)
		}
	}
	said = strings.TrimSuffix(short(said), ".")
	first, size := utf8.DecodeRuneInString(said)
	return string(unicode.ToUpper(first)) + said[size:] + "."
}

// short is a text in one line that is not too long for a sentence.
func short(text string) string {
	const most = 80
	text = strings.Join(strings.Fields(text), " ")
	if utf8.RuneCountInString(text) > most {
		text = string([]rune(text)[:most]) + "…"
	}
	return text
}

// step is a place that the engine names on the way to what went wrong.
var step = regexp.MustCompile(`at line (\d+): (?:(\w+)ControlStructure\((?:Filename='(.+?)' )?Line=\d+ Col=(\d+)\))?`)

// explain says what went wrong while a template was filled in, and where.
func (f *filling) explain(err error) error {
	if strings.Contains(err.Error(), "unable to load template") && f.missing != nil {
		return f.missing
	}
	m := &Mistake{Why: plain(cause(err))}
	for _, at := range step.FindAllStringSubmatch(err.Error(), -1) {
		m.Line, _ = strconv.Atoi(at[1])
		if order := strings.ToLower(at[2]); order != "" {
			column, _ := strconv.Atoi(at[4])
			m.Line = f.read[m.Snippet].lineOf(order, m.Line, column)
		}
		if at[3] != "" && f.read[at[3]] != nil {
			m.Snippet, m.Line = at[3], 0
		}
	}
	return m
}

// lineOf is the line of an order. The engine says where that begins which it works with, and
// for most that is what comes after them.
func (f *file) lineOf(order string, line, column int) int {
	at := column - 1
	for range line - 1 {
		at += 1 + strings.IndexByte(f.body[at-column+1:], '\n')
	}
	for _, t := range slices.Backward(f.tags) {
		if t.word == order && t.at < at {
			return t.line
		}
	}
	return line
}
