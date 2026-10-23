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
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/gonetboot/netboot/apierr"
)

// Edit is a change to a text, in whole lines.
type Edit struct {
	Line   int      // the first that goes, or that the new ones come before, from 1
	Remove int      // how many go
	Lines  []string // what comes there

	// Found is the line that the directive is on afterwards.
	Found int
}

// Apply makes the change to the text that it was worked out for.
func (e Edit) Apply(text string) string {
	lines := strings.Split(text, "\n")
	return strings.Join(slices.Replace(lines, e.Line-1, e.Line-1+e.Remove, e.Lines...), "\n")
}

// Place puts a directive into a text, with the values of its fields. One that is there is
// replaced, unless a file can have several. Without any values it has its defaults, and says
// where the directive would go.
func (f *Format) Place(source, id string, values map[string]string) (Edit, error) {
	i, err := f.index(id)
	if err != nil {
		return Edit{}, err
	}
	if err := checkSize(source); err != nil {
		return Edit{}, err
	}
	after := unix(source)
	if values, err = f.read(after).inCommon(i, values); err != nil {
		return Edit{}, err
	}
	given, err := answers(f.directives[i].Fields, values)
	if err != nil {
		return Edit{}, err
	}

	if strings.TrimSpace(after) == "" {
		after = f.empty()
	}
	for k := range f.directives[i].places() {
		r := f.read(after)
		var old *node
		if !f.directives[i].Repeatable {
			old = r.standing(saying{i, k})
		}
		if after, err = r.put(saying{i, k}, old, given); err != nil {
			return Edit{}, err
		}
	}
	if after, err = f.share(after, i, given); err != nil {
		return Edit{}, err
	}

	edit, err := f.edited(source, after)
	r := f.read(after)
	there := r.standing(saying{i, 0})
	if err != nil {
		return Edit{}, err
	}
	if there == nil {
		return Edit{}, errUnreadable
	}
	for _, n := range r.said(saying{i, 0}) {
		// Of several, it is the one that was not there before.
		if f.directives[i].Repeatable && r.line(n.start) < edit.Line+len(edit.Lines) && r.line(n.end) >= edit.Line {
			there = n
			break
		}
	}
	edit.Found = r.line(there.start)
	edit.settle(source)
	return edit, nil
}

// index is which of the directives has an ID.
func (f *Format) index(id string) (int, error) {
	i := slices.IndexFunc(f.directives, func(d *Directive) bool { return d.ID == id })
	if i < 0 {
		return 0, apierr.NotFound("There is no directive called %s for a file in this format.", id)
	}
	return i, nil
}

var errUnreadable = apierr.Invalid("With this in it, nothing could read the file any more. Look for a character that means something to the format, such as a quote.")

// edited is what makes one text of another, if that can still be read.
func (f *Format) edited(source, after string) (Edit, error) {
	before := unix(source)
	if f.read(after).malformed() != nil && f.read(before).malformed() == nil {
		return Edit{}, errUnreadable
	}
	if before != source {
		after = strings.ReplaceAll(after, "\n", "\r\n")
	}
	return difference(source, after), nil
}

// lines is whether a file of the format is a list of lines, in which nothing holds another.
func (f *Format) lines() bool { return f.Syntax == "debconf" || f.Syntax == "kickstart" }

// empty is what a text begins with that nothing is in yet.
func (f *Format) empty() string {
	switch {
	case f.Syntax == "json":
		return "{\n}\n"
	case f.Prologue != "":
		return strings.TrimSpace(f.Prologue) + "\n"
	}
	return ""
}

// difference is the lines that are not the same in two texts, as one change.
func difference(before, after string) Edit {
	a, b := strings.Split(before, "\n"), strings.Split(after, "\n")
	head := 0
	for head < min(len(a), len(b)) && a[head] == b[head] {
		head++
	}
	tail := 0
	for tail < min(len(a), len(b))-head && a[len(a)-1-tail] == b[len(b)-1-tail] {
		tail++
	}
	return Edit{Line: head + 1, Remove: len(a) - head - tail, Lines: b[head : len(b)-tail]}
}

// settle has an edit begin where the directive does, and not further on because what it puts in
// begins like what was there.
func (e *Edit) settle(source string) {
	if e.Remove == 0 && len(e.Lines) == 0 {
		e.Line = e.Found
	}
	lines := strings.Split(source, "\n")
	for last := len(e.Lines) - 1; e.Remove == 0 && e.Line > e.Found && lines[e.Line-2] == e.Lines[last]; e.Line-- {
		e.Lines = slices.Insert(e.Lines[:last:last], 0, e.Lines[last])
	}
}

// change is something else in a part of a text.
type change struct {
	span
	with string
}

// apply makes some changes. One of a part that has gone already is left out.
func (t *text) apply(changes []change) string {
	slices.SortStableFunc(changes, func(a, b change) int { return a.start - b.start })
	var out strings.Builder
	at := 0
	for _, c := range changes {
		if c.start < at {
			continue
		}
		out.WriteString(t.source[at:c.start])
		out.WriteString(c.with)
		at = c.end
	}
	out.WriteString(t.source[at:])
	return out.String()
}

// put is a text that says what a directive says in one of its places, instead of what is there if
// anything is.
func (r *reading) put(what saying, old *node, given map[string]any) (string, error) {
	d := r.f.directives[what.directive]
	p := d.places()[what.place]
	given = maps.Clone(given)
	given["next"] = r.next(p, old)
	block, err := fillIn(p.Insert, given)
	if err != nil {
		return "", err
	}
	block = trimmed(block)

	var changes []change
	switch {
	case block == "" && old == nil:
	case block == "":
		changes = r.out([]span{r.whole(old)})
	case r.f.lines():
		changes = r.answer(what, block, old)
	case old != nil:
		changes = []change{r.replace(old, block)}
	default:
		c, err := r.insert(what, block)
		if err != nil {
			return "", err
		}
		changes = []change{c}
	}
	if !d.Repeatable && r.f.Syntax != "json" {
		for _, n := range append(r.rivals(what, old), r.astray(p)...) {
			changes = append(changes, r.without(n))
		}
	}
	return r.apply(changes), nil
}

// rivals are what else says for every machine what a directive does, or what it is instead of.
// With them, it would not be clear what holds.
func (r *reading) rivals(what saying, old *node) []*node {
	d := r.f.directives[what.directive]
	name := d.places()[what.place].name
	var found []*node
	for _, i := range append(r.f.instead(d), what.directive) {
		for _, n := range r.said(saying{i, what.place}) {
			another := n.key == name && slices.Contains(r.f.Several, name)
			if n != old && !another && !r.within(n, "if", "for") {
				found = append(found, n)
			}
		}
	}
	return found
}

// standing is what a directive takes the place of: itself, or else its alternative. What a
// loop writes is not one thing, and stays.
func (r *reading) standing(what saying) *node {
	own := slices.DeleteFunc(r.said(what), func(n *node) bool { return r.within(n, "for") })
	if len(own) > 0 {
		// The one for every machine, if there is one.
		return own[max(0, slices.IndexFunc(own, func(n *node) bool { return !r.within(n, "if") }))]
	}
	for _, other := range r.f.instead(r.f.directives[what.directive]) {
		for _, n := range r.said(saying{other, what.place}) {
			if b := r.around(r.whole(n).start); b == nil || b.start < n.up.from {
				return n
			}
		}
	}
	return nil
}

var order = regexp.MustCompile(`<Order>\s*(\d{1,6})\s*</Order>`)

// next is the number that a command of Windows gets, which no other in its list may have. One
// that is replaced keeps its own.
func (r *reading) next(p *place, old *node) int {
	highest := func(n *node) int {
		number := 0
		for _, m := range order.FindAllStringSubmatch(r.source[n.start:n.end], -1) {
			n, _ := strconv.Atoi(m[1]) // It is digits, and few.
			number = max(number, n)
		}
		return number
	}
	if old != nil && highest(old) > 0 {
		return highest(old)
	}
	last := 0
	for _, in := range r.at(steps(p.Path)) {
		last = max(last, highest(in))
	}
	return last + 1
}

// own is a thing with the tags that are a part of it: those that begin in it, and those that
// its directive puts it in with.
func (r *reading) own(n *node) span {
	all := n.span
	for b := r.around(all.end); b != nil; b = b.outer {
		switch {
		case b.start >= all.start:
			all.end = b.end
		case r.ours[b]:
			all = b.span
		default:
			return all
		}
	}
	return all
}

// whole is a thing with the tags that are about nothing else: its own, and a condition with
// only this in it.
func (r *reading) whole(n *node) span {
	all := r.own(n)
	for b := r.around(all.end); b != nil && b.word == "if" && b.other == 0 && b.start >= n.up.from &&
		r.nothing(b.start, all.start) && r.nothing(all.end, b.end); b = b.outer {
		all = b.span
	}
	return all
}

// nothing is whether a part of a text has only blanks, tags and comments in it.
func (t *text) nothing(start, end int) bool {
	for _, c := range t.comments {
		if c.start >= start && c.end <= end {
			if strings.TrimSpace(t.plain[start:c.start]) != "" {
				return false
			}
			start = c.end
		}
	}
	return strings.TrimSpace(t.plain[start:end]) == ""
}

// replace puts a block where something is.
func (r *reading) replace(n *node, block string) change {
	all := r.whole(n)
	if margin, _ := r.margin(n.start); !r.f.lines() {
		block = indented(block, margin, r.unit())
	}
	if _, alone := r.margin(all.start); alone {
		all.start = r.starts[r.line(all.start)-1]
	} else {
		block = strings.TrimLeft(block, " \t")
	}
	if r.f.Syntax != "json" && scan(block).joins(len(block)) && !r.blank(r.line(all.end)+1) {
		block += "\n"
	}
	return change{all, block}
}

// without takes something out, with its lines when there is nothing else on them.
func (r *reading) without(n *node) change { return r.cut(r.whole(n)) }

func (r *reading) cut(all span) change {
	_, alone := r.margin(all.start)
	rest := len(r.source[all.end:]) - len(strings.TrimLeft(r.source[all.end:], " \t"))
	if next := all.end + rest; alone && (next == len(r.source) || r.source[next] == '\n') {
		all.start = r.starts[r.line(all.start)-1]
		all.end = min(next+1, len(r.source))
		// Two empty lines that it stood between become one.
		if i := r.line(all.end); i < len(r.starts) && r.blank(r.line(all.start)-1) && r.blank(i) {
			all.end = r.starts[i]
		}
	}
	return change{all, ""}
}

// margin is the blanks that the line of a place begins with, and alone is whether there is
// nothing else before the place.
func (t *text) margin(at int) (blanks string, alone bool) {
	line := t.source[t.starts[t.line(at)-1]:]
	blanks = line[:len(line)-len(strings.TrimLeft(line, " \t"))]
	return blanks, t.starts[t.line(at)-1]+len(blanks) >= at
}
