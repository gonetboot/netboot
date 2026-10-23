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
	"strings"
)

// setting is a directive as a text has it.
type setting struct {
	directive int
	at        *node             // what it is known by
	places    [][]*spot         // what the text says in each of its places
	with      []*spot           // more lines that belong to it
	shape     *shape            // what it was made as, or nil where that is not to be told
	values    map[string]string // the answers that were given, as far as the text says them
}

// spot is a part of a text that says one thing: a line of a preseed or a kickstart with what is round
// it, or all of something in another format.
type spot struct {
	span
	nodes []*node

	// strange is whether it is not as Netboot would write it, and phrase what it is otherwise. It can
	// be that but for the condition round it, which it does not have.
	strange, inner bool
	phrase         *phrase
	answers        []answered // where they are in the text
}

// settings are all that a text has, in its order. With them comes what in the text belongs to one.
func (r *reading) settings() ([]*setting, map[*node]bool, error) {
	var all []*setting
	taken := map[*node]bool{}
	for _, says := range r.says {
		for _, name := range r.f.directives[says.directive].With {
			r.with[name] = true
		}
	}
	for i, d := range r.f.directives {
		if _, err := r.f.shapes(d); err != nil {
			return nil, nil, err
		}
		here := map[*node]bool{}
		nodes := r.said(saying{i, 0})
		for _, n := range nodes {
			if here[n] {
				continue
			}
			one := &setting{directive: i, at: n, places: make([][]*spot, len(d.places()))}
			run := []*node{n}
			switch {
			case d.several:
				run = slices.DeleteFunc(slices.Clone(nodes), func(other *node) bool { return r.branched(r.own(other).start) != r.branched(r.own(n).start) })
			case r.f.lines():
				run = slices.Clone(r.run(n))
				for _, other := range nodes {
					// It can say two things that it is known by, and they need not be together.
					alike := func(one *node) bool { return one.key == other.key }
					if !here[other] && !slices.ContainsFunc(run, alike) && r.branched(r.own(other).start) == r.branched(r.own(n).start) {
						run = append(run, other)
					}
				}
			}
			for _, n := range run {
				taken[n], here[n] = true, true
			}
			one.places[0] = r.spots(run)
			for k := 1; k < len(one.places); k++ {
				one.places[k] = r.spots(r.besides(r.said(saying{i, k}), n))
			}
			all = append(all, one)
		}
	}
	slices.SortStableFunc(all, func(a, b *setting) int { return a.at.start - b.at.start })
	for _, one := range all {
		if err := r.understand(one, taken); err != nil {
			return nil, nil, err
		}
	}
	for _, one := range all {
		for _, n := range r.root.kids {
			if !taken[n] && slices.Contains(r.f.directives[one.directive].With, n.key) {
				taken[n] = true
				one.with = append(one.with, r.spots([]*node{n})...)
			}
		}
	}
	return all, taken, nil
}

// besides is which of some nodes goes with another: one that is in the same thing, or else the first.
func (r *reading) besides(all []*node, to *node) []*node {
	if i := slices.IndexFunc(all, func(n *node) bool { return n.up == to.up }); i > 0 {
		return all[i : i+1]
	}
	return all[:min(1, len(all))]
}

// spots are the nodes with the tags round them, those together that are in the same.
func (r *reading) spots(nodes []*node) []*spot {
	var all []*spot
	for _, n := range nodes {
		own := r.own(n)
		if last := len(all) - 1; last >= 0 && all[last].span == own {
			all[last].nodes = append(all[last].nodes, n)
			continue
		}
		all = append(all, &spot{span: own, nodes: []*node{n}})
	}
	return all
}

// understand finds the answers that a setting was made with. Of all that its directive can look
// like, it is the one with the least that is strange to it or missing.
func (r *reading) understand(s *setting, taken map[*node]bool) error {
	d := r.f.directives[s.directive]
	shapes, err := r.f.shapes(d)
	if err != nil {
		return err
	}
	if d.Insert == "" {
		s.values = map[string]string{}
		return nil
	}
	type match struct {
		shape  *shape
		places [][]*spot
		values map[string]string
	}
	var best []match
	least := -1
	for _, one := range shapes {
		if least == 0 && best[0].shape.way != one.way {
			break // It is as if somebody had just put it in.
		}
		if !strings.Contains(r.source, one.way.Needs) {
			continue
		}
		m := match{one, make([][]*spot, len(s.places)), maps.Clone(one.fixed)}
		cost, fits := 0, true
		for k := range s.places {
			var more int
			if m.places[k], more, fits = r.compare(s.places[k], one.places[k], m.values, taken, k == 0); !fits {
				break
			}
			cost += more
		}
		for name, others := range one.not {
			fits = fits && !slices.Contains(others, m.values[name])
		}
		switch {
		case !fits:
		case least < 0 || cost < least:
			best, least = []match{m}, cost
		case cost == least:
			best = append(best, m)
		}
	}
	if len(best) == 0 {
		for _, place := range s.places {
			for _, spot := range place {
				spot.strange = true
			}
		}
		return nil
	}
	first := best[0]
	s.shape, s.places, s.values = first.shape, first.places, first.values
	for _, other := range best[1:] {
		// What could have been one or the other is not said.
		maps.DeleteFunc(s.values, func(name, value string) bool {
			also, any := other.values[name]
			return other.shape.way == first.shape.way && any && also != value
		})
	}
	if least >= strange {
		// Nor is what somebody has said in another way. Without any other answer, nothing is known.
		for name := range first.shape.fixed {
			delete(s.values, name)
		}
		if len(s.values) == 0 {
			s.shape, s.values = nil, nil
		}
	}
	for _, place := range s.places {
		for _, spot := range place {
			for _, n := range spot.nodes {
				taken[n] = true
			}
		}
	}
	return nil
}

// Costs of what a text has in its own way, and of what it does not have.
const (
	strange = 100
	absent  = 1
)

// compare holds what a text says in a place against what a shape does. The answers that it finds go to
// the others, which must be the same where there are any.
func (r *reading) compare(spots []*spot, phrases []phrase, values map[string]string, taken map[*node]bool, main bool) (found []*spot, cost int, fits bool) {
	left := make([]*phrase, len(phrases))
	for i := range phrases {
		left[i] = &phrases[i]
	}
	take := func(one *spot) bool {
		one = &spot{span: one.span, nodes: one.nodes}
		for i, p := range left {
			if p != nil && p.alike(one) {
				if some, same := r.match(one, p, values); same {
					maps.Copy(values, some)
					one.phrase, left[i] = p, nil
					found = append(found, one)
					return true
				}
			}
		}
		for i, p := range left {
			if p != nil && p.alike(one) && len(p.marks) == 0 {
				one.phrase, one.strange, left[i] = p, true, nil
				found, cost = append(found, one), cost+strange
				return true
			}
		}
		return false
	}
	for _, one := range spots {
		if !take(one) {
			return nil, 0, false
		}
	}
	// The rest of it can be anywhere else in a list of lines.
	for _, p := range slices.Clone(left) {
		if p == nil || !main || len(p.names) == 0 || !r.f.lines() {
			continue
		}
		at := slices.IndexFunc(r.root.kids, func(n *node) bool {
			return n.key == p.names[0] && !taken[n] && !r.within(n, "if", "for")
		})
		if at < 0 {
			continue
		}
		apart := func(n *node) bool { return r.own(n) != r.own(r.root.kids[at]) }
		one := r.spots(slices.DeleteFunc(slices.Clone(r.root.kids), apart))[0]
		if r.with[p.names[0]] { // It goes with another, and stays with that.
			if _, same := r.match(one, p, values); same {
				left[slices.Index(left, p)] = nil
			}
		} else if !take(one) {
			return nil, 0, false
		}
	}
	for _, p := range left {
		if p != nil {
			cost += absent
		}
	}
	return found, cost, true
}

// alike is whether something has the names that a phrase would.
func (p *phrase) alike(s *spot) bool {
	if len(p.names) == 0 {
		return true
	}
	names := make([]string, len(s.nodes))
	for i, n := range s.nodes {
		names[i] = n.key
	}
	return slices.Equal(names, p.names)
}

var (
	remark  = regexp.MustCompile(`(?m)^[ \t]*#.*$`)
	remarks = regexp.MustCompile(`(?m)(^|[ \t])#.*$`)
	option  = regexp.MustCompile(`(^|\s)--?[a-z]`)
)

// bare is a part of the text without what is only there for people, which becomes blanks.
func (r *reading) bare(s *spot) string {
	text := []byte(r.source[s.start:s.end])
	wipe := func(from, to int) {
		for i := max(from, s.start); i < min(to, s.end); i++ {
			if text[i-s.start] != '\n' {
				text[i-s.start] = ' '
			}
		}
	}
	for _, c := range r.comments {
		wipe(c.start, c.end)
	}
	for _, t := range r.tags {
		if t.kind == '#' {
			wipe(t.start, t.end)
		}
	}
	for _, n := range s.nodes {
		like := remark // of a script, where any other # may well be a part of it
		switch {
		case r.f.Syntax == "yaml", r.f.Syntax == "kickstart" && !sections[n.key]:
			r.afterLines(n, wipe)
			continue
		case r.f.Syntax != "kickstart":
			continue
		case n.key == "%packages":
			like = remarks
		}
		for _, at := range like.FindAllStringIndex(r.source[n.start:n.end], -1) {
			wipe(n.start+at[0], n.start+at[1])
		}
	}
	return string(text)
}

// afterLines finds the remarks at the end of the lines that a thing begins on, and all in it.
func (r *reading) afterLines(n *node, wipe func(from, to int)) {
	end := n.start + strings.IndexByte(r.plain[n.start:]+"\n", '\n')
	quote := byte(0)
	for i := n.start; i < end; i++ {
		switch c := r.plain[i]; {
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case c == '#' && i > n.start && (r.plain[i-1] == ' ' || r.plain[i-1] == '\t'):
			wipe(i, end)
			i = end
		}
	}
	for _, kid := range n.kids {
		r.afterLines(kid, wipe)
	}
}

// match is the answers that a part of a text was made with, if it was made with a phrase, and if
// none of them is another than what is known already.
func (r *reading) match(s *spot, p *phrase, known map[string]string) (map[string]string, bool) {
	text := r.bare(s)
	all, inner, fits := p.find(text)
	if !fits {
		return nil, false
	}
	found := map[string]string{}
	for i, m := range all {
		value := text[m.start:m.end]
		if m.field.Type == "snippets" {
			value = r.source[s.start+m.start : s.start+m.end] // with whatever anybody remarked in it
		} else if plain := outside(value); r.f.quotes(plain) && !m.quoted {
			// Quotes round all of an answer are only how it is written there.
			value = value[1 : len(value)-1]
			all[i].start, all[i].end = m.start+1, m.end-1
		}
		value, fits := r.f.answer(value, m.mark)
		if before, any := known[m.field.Name]; !fits || any && before != value {
			return nil, false
		}
		if before, any := found[m.field.Name]; any && before != value {
			return nil, false
		}
		found[m.field.Name] = value
	}
	for i := range all {
		all[i].start, all[i].end = all[i].start+s.start, all[i].end+s.start
	}
	s.inner, s.answers = inner, all
	return found, true
}

// quotes is whether there are quotes round all of an answer, in a format where they are not a part
// of it, and nothing in it that means something else between them.
func (f *Format) quotes(answer string) bool {
	last := len(answer) - 1
	return (f.Syntax == "yaml" || f.Syntax == "kickstart") && last > 0 && (answer[0] == '\'' || answer[0] == '"') && answer[last] == answer[0] &&
		!strings.ContainsAny(answer[1:last], answer[:1]+`\`)
}

// answer is what somebody has answered whose answer became this, and whether it can be one.
func (f *Format) answer(text string, m mark) (string, bool) {
	switch {
	case m.field.Type == "choice":
		return text, slices.Contains(m.field.Options, text)
	case m.field.Type == "snippets":
		return text, true
	case m.field.listed():
		if f.lines() { // One that goes on, on the next line.
			text = strings.ReplaceAll(text, "\\\n", " \n")
		}
		all, fit := m.list(text)
		return strings.Join(all, "\n"), fit
	}
	plain := outside(text)
	switch {
	case m.quoted && strings.Contains(plain, `"`),
		f.Syntax == "xml" && strings.ContainsAny(plain, "<>"),
		f.Syntax == "kickstart" && !m.quoted && option.MatchString(plain):
		return "", false
	case m.escaped:
		text = unescaped(text)
	}
	return text, true
}

// list cuts a list at what is between two names, and says whether they are names.
func (m *mark) list(text string) ([]string, bool) {
	if m.between.MatchString(" ") || m.between.MatchString(",") {
		all := m.field.list(text)
		return all, len(all) > 0
	}
	var all []string
	at := 0
	for _, cut := range append(m.between.FindAllStringIndex(outside(text), -1), []int{len(text), len(text)}) {
		name := strings.TrimSpace(text[at:cut[0]])
		if len(m.field.list(name)) != 1 || strings.ContainsAny(outside(name), "<>\"") {
			return nil, false
		}
		all = append(all, name)
		at = cut[1]
	}
	return all, true
}

// outside is a text with something of no meaning in the place of its tags.
func outside(text string) string {
	plain := []byte(text)
	for _, a := range atoms(text) {
		for i := a.start; i < a.end; i++ {
			plain[i] = 'x'
		}
	}
	return string(plain)
}
