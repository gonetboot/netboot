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
	"strings"
	"unicode"
)

// way is how a file can say what a directive does. The first is its insert, and the others are how
// files have it that nobody has made with that.
type way struct {
	// Given are the answers that it is for. A field that is not among them can have any.
	Given map[string]string

	// Needs is what has to be somewhere in the file for it to mean that.
	Needs string

	// Called is what a file has other words for: it is the insert, but for these.
	Called map[string]string

	Insert string
	Also   []string // what it says in the other places, if that is not the same either
}

// shape is what a directive puts in for some answers, with a mark in the place of all others. What
// a file has is held against each of them, to see which answers it was made with.
type shape struct {
	way    *way
	fixed  map[string]string   // the answers that it is for
	not    map[string][]string // the answers that it is not for, because there are others for them
	places [][]phrase          // what it says in each place
}

// phrase is what stays together of that: a line of a preseed or a kickstart, or all there is in
// another format.
type phrase struct {
	names   []string // of its lines, and none where that depends on an answer
	pattern *regexp.Regexp
	marks   []mark // what each group of the pattern is

	// inner is without the condition that is round all of it, which a file may well not have, and
	// ordered a command of a kickstart with its options by their names.
	inner, ordered *phrase
}

// mark is where an answer goes.
type mark struct {
	field   *Field
	between *regexp.Regexp // two of a list
	quoted  bool           // whether it stands in quotes
	escaped bool           // whether it is written as XML has it
}

// Marks are letters that nobody has in a file.
const (
	firstMark = '\uE100' // of a field, and two more for the others of a list
	lastMark  = '\uF8FF'
	number    = '\uE000' // the number that a command of Windows gets
	afterMark = "<"      // to see what becomes of it
)

// marked is what an insert is given to see where the answer to a field goes.
func (f *Field) marked(i int) string {
	first := firstMark
	for range i {
		first += 3
	}
	switch {
	case f.listed():
		return string([]rune{first, ' ', first + 1, ' ', first + 2})
	case f.Type == "text":
		return string(first) + afterMark
	}
	return string(first)
}

// shapes are all that a directive has. Its answers decide what lines there are, so there is one for
// each that says something else than the others do.
func (f *Format) shapes(d *Directive) ([]*shape, error) {
	d.once.Do(func() {
		for i := range d.Ways {
			var some []*shape
			if some, d.flaw = f.shapesOf(d, &d.Ways[i]); d.flaw != nil {
				return
			}
			d.shapes = append(d.shapes, some...)
		}
	})
	return d.shapes, d.flaw
}

func (f *Format) shapesOf(d *Directive, w *way) ([]*shape, error) {
	first := make([][]string, len(d.Fields)) // what each field is given in turn
	for i := range d.Fields {
		field := &d.Fields[i]
		switch given, only := w.Given[field.Name]; {
		case only:
			first[i] = []string{given}
		case field.Type == "boolean":
			first[i] = []string{field.Default, map[string]string{"true": "false", "false": "true"}[field.Default]}
		default:
			first[i] = []string{field.marked(i)}
		}
	}
	tries := slices.Clone(first)
	for i := range d.Fields {
		if first[i][0] == d.Fields[i].marked(i) {
			var err error
			if tries[i], err = f.telling(d, w, first, i); err != nil {
				return nil, err
			}
		}
	}

	var all []*shape
	seen := map[string]bool{}
	err := every(tries, func(given []string) error {
		said, err := d.say(w, given)
		if key := strings.Join(said, "\x00"); err != nil || seen[key] {
			return err
		} else {
			seen[key] = true
		}
		one := &shape{way: w, fixed: map[string]string{}, not: map[string][]string{}, places: make([][]phrase, len(said))}
		for i := range d.Fields {
			if field := &d.Fields[i]; given[i] != field.marked(i) {
				one.fixed[field.Name] = given[i]
			} else {
				one.not[field.Name] = tries[i][1:]
			}
		}
		for place, text := range said {
			one.places[place] = f.phrases(d, text)
		}
		all = append(all, one)
		return nil
	})
	return all, err
}

// every goes through all that can be made with one of each.
func every(tries [][]string, do func(given []string) error) error {
	given := make([]string, len(tries))
	var from func(i int) error
	from = func(i int) error {
		if i == len(tries) {
			return do(slices.Clone(given))
		}
		for _, one := range tries[i] {
			given[i] = one
			if err := from(i + 1); err != nil {
				return err
			}
		}
		return nil
	}
	return from(0)
}

// telling is what a field has to be given to see all that its directive can say: a mark, for any
// answer that goes in as it is, and each that an insert asks about, such as none for the size of
// the swap.
func (f *Format) telling(d *Directive, w *way, tries [][]string, i int) ([]string, error) {
	field := &d.Fields[i]
	mark := field.marked(i)
	letter := string([]rune(mark)[:1])
	answers := field.Options
	if field.Type == "text" && field.Default != "" {
		answers = []string{field.Default}
	}

	found := []string{mark}
	tries = slices.Clone(tries)
	for _, answer := range answers {
		put := strings.NewReplacer(letter+afterMark, answer, letter+escaped(afterMark), escaped(answer), letter, answer)
		tries[i] = []string{answer}
		err := every(tries, func(given []string) error {
			said, err := d.say(w, given)
			if err != nil {
				return err
			}
			given[i] = mark
			with, err := d.say(w, given)
			if err != nil {
				return err
			}
			all := strings.Join(with, "")
			if field.Type == "choice" && !strings.Contains(all, letter) || strings.Join(said, "") != put.Replace(all) {
				if !slices.Contains(found, answer) {
					found = append(found, answer)
				}
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	if len(found) == len(answers)+1 && field.Type == "choice" {
		found = found[1:]
	}
	if field.CanBeEmpty() {
		found = append(found, "")
	}
	return found, nil
}

// say is what a directive says with an answer to each of its fields.
func (d *Directive) say(w *way, given []string) ([]string, error) {
	all := map[string]any{"next": string(number)}
	for i, field := range d.Fields {
		all[field.Name] = given[i]
		if field.Type == "boolean" {
			all[field.Name] = given[i] == "true"
		}
	}
	return d.says(w, all)
}

// says is what a directive says in each of its places.
func (d *Directive) says(w *way, given map[string]any) ([]string, error) {
	places := d.places()
	said := make([]string, len(places))
	for i, p := range places {
		insert := p.Insert
		if i == 0 {
			insert = w.Insert
		} else if len(w.Also) > 0 {
			insert = w.Also[i-1]
		}
		var err error
		if said[i], err = filled(insert, given); err != nil {
			return nil, err
		}
	}
	return said, nil
}

// filled is what an insert says, without the empty lines round it.
func filled(insert string, given map[string]any) (string, error) {
	text, err := fillIn(insert, given)
	return trimmed(text), err
}

// trimmed is a text without the empty lines round it, and without blanks after an empty value.
func trimmed(text string) string {
	if strings.TrimSpace(text) == "" {
		return ""
	}
	return strings.TrimRight(strings.TrimLeft(text, "\n"), " \n")
}

// phrases makes patterns of what a directive says in a place.
func (f *Format) phrases(d *Directive, text string) []phrase {
	switch {
	case text == "":
		return nil
	case !f.lines():
		return []phrase{f.phrase(d, text)}
	}
	var all []phrase
	for _, p := range pieces(f.Syntax, text) {
		one := f.phrase(d, p.text)
		if one.names = p.names; strings.IndexFunc(p.names[0], func(r rune) bool { return r >= firstMark }) >= 0 {
			one.names = nil
		}
		d.several = d.several || slices.ContainsFunc(all, func(p phrase) bool { return slices.Equal(p.names, one.names) })
		all = append(all, one)
	}
	return all
}

func (f *Format) phrase(d *Directive, text string) phrase {
	one := f.pattern(d, text)
	if inner := inside(text); inner != text {
		without := f.pattern(d, inner)
		one.inner = &without
	}
	if f.Syntax == "kickstart" && !strings.Contains(text, "\n") {
		words, _ := inOrder(text)
		ordered := f.pattern(d, words)
		one.ordered = &ordered
	}
	return one
}

// answered is where an answer stands in a text.
type answered struct {
	mark
	span
}

// find is where the answers are in a text that says what a phrase does, and whether it does so
// without the condition that is round that.
func (p *phrase) find(text string) (all []answered, inner, fits bool) {
	at := p.pattern.FindStringSubmatchIndex(text)
	var places []int
	if at == nil && p.inner != nil {
		inner, p = true, p.inner
		at = p.pattern.FindStringSubmatchIndex(text)
	} else if at == nil && p.ordered != nil {
		text, places = inOrder(text)
		p = p.ordered
		at = p.pattern.FindStringSubmatchIndex(text)
	}
	if at == nil {
		return nil, false, false
	}
	for i, m := range p.marks {
		one := answered{m, span{at[2*i+2], at[2*i+3]}}
		if places != nil {
			first, last := places[one.start], places[one.end-1]
			if last-first != one.end-one.start-1 {
				return nil, false, false // It is of two words, which were not together.
			}
			one.span = span{first, last + 1}
		}
		all = append(all, one)
	}
	return all, inner, true
}

// inOrder is a command of a kickstart with its options by their names, after all else. With it comes
// where in the text each byte of it is.
func inOrder(text string) (string, []int) {
	var words []span
	begun, quote := -1, byte(0)
	plain := outside(text) + "\n"
	for at := range len(plain) {
		letter := plain[at]
		blank := letter == ' ' || letter == '\t' || letter == '\n'
		switch {
		case quote == 0 && blank || at == len(text):
			if begun >= 0 && text[begun:at] != `\` {
				words = append(words, span{begun, at})
			}
			begun = -1
			continue
		case begun < 0:
			begun = at
		}
		if letter == quote {
			quote = 0
		} else if quote == 0 && (letter == '"' || letter == '\'') {
			quote = letter
		}
	}
	if len(words) > 1 {
		slices.SortStableFunc(words[1:], func(a, b span) int {
			name := func(s span) string {
				if word, _, _ := strings.Cut(text[s.start:s.end], "="); word[0] == '-' || word[0] == '{' {
					return word
				}
				return ""
			}
			return strings.Compare(name(a), name(b))
		})
	}
	var out strings.Builder
	var places []int
	for i, word := range words {
		if i > 0 {
			out.WriteByte(' ')
			places = append(places, word.start-1)
		}
		out.WriteString(text[word.start:word.end])
		for at := word.start; at < word.end; at++ {
			places = append(places, at)
		}
	}
	return out.String(), places
}

// inside is a text without the condition that is round all of it, if there is one.
func inside(text string) string {
	t := scan(text)
	if len(t.blocks) == 0 || t.blocks[0].span != (span{0, len(text)}) || t.blocks[0].word != "if" || t.blocks[0].other > 0 {
		return text
	}
	return strings.Trim(text[t.tags[0].end:t.tags[len(t.tags)-1].start], "\n")
}

// likeness writes a pattern for a text that somebody can have laid out in another way.
type likeness struct {
	strings.Builder
	round        string // the letters that can have blanks round them, or none
	blank, loose bool   // whether there were any, or can be
}

func (f *Format) like() *likeness {
	return &likeness{round: map[string]string{"xml": "<>", "json": "{}[],:", "yaml": "[],"}[f.Syntax]}
}

// next is before a letter, or whatever is in the place of one.
func (l *likeness) next(letter rune) {
	round := strings.ContainsRune(l.round, letter)
	switch {
	case l.loose || round:
		l.WriteString(`\s*`)
	case l.blank:
		l.WriteString(`\s+`)
	}
	l.blank, l.loose = false, round
}

func (l *likeness) add(text string) {
	for _, letter := range text {
		if unicode.IsSpace(letter) {
			l.blank = true
			continue
		}
		l.next(letter)
		l.WriteString(regexp.QuoteMeta(string(letter)))
	}
}

// pattern is what a text with marks in it looks like in a file.
func (f *Format) pattern(d *Directive, text string) phrase {
	var p phrase
	out := f.like()
	out.WriteString(`\A`)
	out.loose = true
	for text != "" {
		at := strings.IndexFunc(text, func(r rune) bool { return r == number || r >= firstMark && r <= lastMark })
		if at < 0 {
			out.add(text)
			break
		}
		out.add(text[:at])
		quoted := strings.HasSuffix(text[:at], `"`)
		letters := []rune(text[at:])
		letter := letters[0]
		text = string(letters[1:])
		if letter == number {
			out.next(letter)
			out.WriteString(`\d+`)
			continue
		}
		m := mark{field: &d.Fields[(letter-firstMark)/3], quoted: quoted}
		if m.field.Type == "snippets" {
			out.blank, out.loose = false, false
			out.WriteString(`[ \t]*`)
		}
		out.next(letter)
		any := `((?:\{\{.*?\}\}|.)+?)` // with the blanks in a tag, which are not those between two values
		switch {
		case m.field.listed():
			second, third := strings.IndexRune(text, letter+1), strings.IndexRune(text, letter+2)
			between := f.like()
			between.add(text[:second])
			between.next(letter)
			m.between = regexp.MustCompile(between.String())
			text = text[third+len(string(letter)):]
			any = `((?s:.+?))`
		case m.field.Type == "snippets":
			// They begin on a line of their own, with whatever that begins with.
			any = `(?:\A|\n)((?s:.+?))`
		case m.field.Type == "text":
			if text, m.escaped = strings.CutPrefix(text, escaped(afterMark)); !m.escaped {
				text = strings.TrimPrefix(text, afterMark)
			}
		}
		out.WriteString(any)
		p.marks = append(p.marks, m)
	}
	out.WriteString(`\s*\z`)
	p.pattern = regexp.MustCompile(out.String())
	return p
}
