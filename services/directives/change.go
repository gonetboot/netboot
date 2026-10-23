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
	"slices"
	"strings"

	"github.com/gonetboot/netboot/apierr"
)

// Change gives a setting that a text has other answers. It is the one on a line, of a directive or
// of its alternative, whose place the directive takes then. Answers that are not given stay as they
// are, and so does all in the text that has nothing to do with them.
func (f *Format) Change(source, id string, line int, values map[string]string) (Edit, error) {
	r, s, i, err := f.on(source, id, line)
	if err != nil {
		return Edit{}, err
	}
	after, given, err := r.changed(s, i, values)
	if err == nil {
		after, err = f.share(after, i, given)
	}
	if err != nil {
		return Edit{}, err
	}
	edit, err := f.edited(source, after)
	r = f.read(after)
	if there := r.nearest(saying{i, 0}, s.at.start); there != nil {
		edit.Found = r.line(there.start)
	}
	return edit, err
}

// TakeOut takes the setting out of a text that is on a line, with all that is only there for it.
func (f *Format) TakeOut(source, id string, line int) (Edit, error) {
	r, s, _, err := f.on(source, id, line)
	if err != nil {
		return Edit{}, err
	}
	var gone []span
	for k, p := range f.directives[s.directive].places() {
		for _, one := range s.places[k] {
			if !p.Stays {
				gone = append(gone, one.span)
			}
		}
	}
	for _, one := range s.with {
		// Where it is in another branch of a condition, it is about other machines.
		if r.branched(one.start) == r.branched(r.own(s.at).start) {
			gone = append(gone, one.span)
		}
	}
	edit, err := f.edited(source, r.apply(r.out(gone)))
	edit.Found = edit.Line
	return edit, err
}

// on is the setting on a line of a text that is a directive's, or its alternative's. With it comes
// which directive that is.
func (f *Format) on(source, id string, line int) (*reading, *setting, int, error) {
	i, err := f.index(id)
	if err != nil {
		return nil, nil, 0, err
	}
	if err := checkSize(source); err != nil {
		return nil, nil, 0, err
	}
	r := f.read(unix(source))
	all, _, err := r.settings()
	if err != nil {
		return nil, nil, 0, err
	}
	either := append(f.instead(f.directives[i]), i)
	for _, s := range all {
		for _, one := range slices.Concat(append(slices.Clone(s.places), s.with)...) {
			if slices.Contains(either, s.directive) && r.line(one.start) <= line && r.line(one.end) >= line {
				return r, s, i, nil
			}
		}
	}
	return nil, nil, 0, apierr.NotFound("“%s” is not on line %d of this file.", f.directives[i].Label, line)
}

// changed is the text in which a setting has other answers, and all its answers.
func (r *reading) changed(s *setting, i int, values map[string]string) (string, map[string]any, error) {
	d := r.f.directives[i]
	all := map[string]string{}
	if s.directive == i {
		maps.Copy(all, s.values)
	}
	maps.Copy(all, values)
	given, err := answers(d.Fields, all)
	if err != nil {
		return "", nil, err
	}

	text := r.source
	var left []int // the places that it is still to be put in
	if s.directive == i && s.shape != nil {
		if text, left, err = r.amended(s, given, values); err != nil {
			return "", nil, err
		}
	} else {
		for k := range d.places() {
			left = append(left, k)
		}
	}
	for _, k := range left {
		now := r.f.read(text)
		near := s.at.start
		if main := now.nearest(saying{i, 0}, near); k > 0 && main != nil {
			near = main.start
		}
		old := now.nearest(saying{s.directive, k}, near)
		if text, err = now.put(saying{i, k}, old, given); err != nil {
			return "", nil, err
		}
	}
	return text, given, nil
}

// nearest is what a directive says in one of its places the least far from some place in the text.
func (r *reading) nearest(what saying, at int) *node {
	var found *node
	far := func(n *node) int { return max(n.start-at, at-n.start) }
	for _, n := range r.said(what) {
		if found == nil || far(n) < far(found) {
			found = n
		}
	}
	return found
}

// share gives other settings the answers that they have in common with one, such as the file system
// that the root partition is made with.
func (f *Format) share(text string, i int, given map[string]any) (string, error) {
	for _, field := range f.directives[i].Fields {
		if !field.Shared {
			continue
		}
		want := given[field.Name].(string)
		for j, d := range f.directives {
			if j == i || !d.shares(field.Name) {
				continue
			}
			for n, left := 0, true; left; n++ {
				r := f.read(text)
				all, _, err := r.settings()
				if err != nil {
					return "", err
				}
				all = slices.DeleteFunc(all, func(s *setting) bool { return s.directive != j })
				if left = n+1 < len(all); n >= len(all) {
					break
				}
				if has, any := all[n].values[field.Name]; any && has != want {
					if text, _, err = r.changed(all[n], j, map[string]string{field.Name: want}); err != nil {
						return "", err
					}
				}
			}
		}
	}
	return text, nil
}

// shares is whether a directive has a field that is one answer with others of that name.
func (d *Directive) shares(name string) bool {
	return slices.ContainsFunc(d.Fields, func(f Field) bool { return f.Shared && (f.Name == name || name == "") })
}

// inCommon is some answers for a directive, with those that it has in common with others as they have
// them already, where they are not given.
func (r *reading) inCommon(i int, values map[string]string) (map[string]string, error) {
	if !r.f.directives[i].shares("") {
		return values, nil
	}
	all, _, err := r.settings()
	if err != nil {
		return nil, err
	}
	with := map[string]string{}
	for _, field := range r.f.directives[i].Fields {
		for _, s := range all {
			if has, any := s.values[field.Name]; field.Shared && any && s.directive != i {
				with[field.Name] = has
			}
		}
	}
	maps.Copy(with, values)
	return with, nil
}

// fits is whether a way is for some answers.
func (w *way) fits(given map[string]any) bool {
	for name, only := range w.Given {
		if value := given[name]; value != only && value != (only == "true") {
			return false
		}
	}
	return true
}

// usual is the way in which a directive is put in.
func (d *Directive) usual() *way {
	i := slices.IndexFunc(d.Ways, func(w way) bool { return w.Needs == "" })
	return &d.Ways[i]
}

// amended is the text in which a setting has other answers. Only those of its lines are written anew
// that they make a difference to. With it comes in which places it says something now where it did
// not say anything.
func (r *reading) amended(s *setting, given map[string]any, values map[string]string) (string, []int, error) {
	d := r.f.directives[s.directive]
	before, err := answers(d.Fields, s.values)
	if err != nil {
		return "", nil, err
	}
	anew := false // whether there is an answer to what the text does not say, or in its own way
	for name := range values {
		if _, known := s.values[name]; !known {
			anew = true
			if only, any := s.shape.fixed[name]; !any {
				before[name] = nobodys
			} else if _, choice := before[name].(bool); choice {
				before[name] = only == "true"
			} else {
				before[name] = only
			}
		}
	}
	given = maps.Clone(given)
	given["next"] = r.next(&d.place, s.at)
	before["next"] = given["next"]
	as := s.shape.way
	was, err := d.says(as, before)
	if err != nil {
		return "", nil, err
	}
	if !as.fits(given) {
		as = d.usual()
	}
	now, err := d.says(as, given)
	if err != nil {
		return "", nil, err
	}

	var changes []change
	var gone []span
	var left []int
	for k, spots := range s.places {
		switch {
		case was[k] == now[k] && !anew:
		case len(spots) == 0:
			left = append(left, k)
		case now[k] == "":
			for _, one := range spots {
				gone = append(gone, one.span)
			}
		default:
			more, without := r.rewritten(spots, s.shape.places[k], r.f.parts(was[k]), r.f.parts(now[k]), anew)
			changes, gone = append(changes, more...), append(gone, without...)
		}
	}
	return r.apply(append(changes, r.out(gone)...)), left, nil
}

// nobodys is an answer that nobody gives.
const nobodys = "\uE0FF"

// parts are what stays together of what a directive says in a place.
func (f *Format) parts(text string) []piece {
	switch {
	case text == "":
		return nil
	case f.lines():
		return pieces(f.Syntax, text)
	}
	return []piece{{text: text}}
}

// rewritten is what has to change for the pieces of a setting to become others, and which of its
// spots go. Each spot is as one of the phrases, and there is one of those for each piece. Those that
// are in no way of ours stay as they are, unless the setting is answered anew.
func (r *reading) rewritten(spots []*spot, phrases []phrase, was, now []piece, anew bool) ([]change, []span) {
	becomes, of := make([]int, len(was)), make([]int, len(now)) // which one of the others, or -1
	for i := range becomes {
		becomes[i] = -1
	}
	for j := range of {
		of[j] = -1
	}
	pair := func(alike func(a, b piece) bool) {
		for i := range was {
			for j := range now {
				if becomes[i] < 0 && of[j] < 0 && alike(was[i], now[j]) {
					becomes[i], of[j] = j, i
				}
			}
		}
	}
	pair(func(a, b piece) bool { return a.text == b.text })
	pair(func(a, b piece) bool { return slices.Equal(a.names, b.names) })
	pair(func(a, b piece) bool { return true }) // such as a reboot that is to be a poweroff

	var changes []change
	var gone []span
	stands := make([]*spot, len(now)) // where each is in the text
	for _, one := range spots {
		i := slices.IndexFunc(phrases, func(p phrase) bool { return one.phrase != nil && p.pattern == one.phrase.pattern })
		if i < 0 || becomes[i] < 0 {
			gone = append(gone, one.span)
			continue
		}
		j := becomes[i]
		stands[j] = one
		if was[i].text != now[j].text || one.strange && anew {
			changes = append(changes, r.rewrite(one, was[i].text, now[j].text)...)
		}
	}
	for j, p := range now {
		// What the text did without before, it does without now.
		if stands[j] != nil || of[j] >= 0 && was[of[j]].text == p.text {
			continue
		}
		if other := r.elsewhere(p.names[0], spots); other != nil {
			if one := r.spots([]*node{other})[0]; r.source[one.start:one.end] != p.text {
				changes = append(changes, change{one.span, p.text})
			}
			continue
		}
		// It goes after the nearest that comes before it, or else before the first.
		var beside *spot
		for i, other := range stands {
			if other != nil && (beside == nil || i < j) {
				beside = other
			}
		}
		if beside == nil {
			beside = spots[0]
		}
		after := slices.Index(stands, beside) < j
		changes = append(changes, r.another(beside, p.text, after))
	}
	return changes, gone
}

// elsewhere is the line by which a preseed or a kickstart says something already for every machine,
// other than in some spots. An installer goes by the last, so there must not be another.
func (r *reading) elsewhere(name string, spots []*spot) *node {
	for _, n := range r.root.kids {
		theirs := !slices.ContainsFunc(spots, func(s *spot) bool { return n.start >= s.start && n.start < s.end })
		if n.key == name && theirs && !slices.Contains(r.f.Several, name) && !r.within(n, "if", "for") {
			return n
		}
	}
	return nil
}

// another puts a line of a preseed or a kickstart before or after one that is there.
func (r *reading) another(beside *spot, text string, after bool) change {
	if scan(text).joins(len(text)) {
		text += "\n"
	}
	if !after {
		at := r.starts[r.line(beside.start)-1]
		return change{span{at, at}, text + "\n"}
	}
	if r.joins(beside.end) {
		text = "\n" + text
	}
	return change{span{beside.end, beside.end}, "\n" + text}
}

// rewrite has a part of a text say something else than it did. What somebody wrote round it and
// between its lines stays.
func (r *reading) rewrite(s *spot, was, now string) []change {
	if s.inner {
		was, now = inside(was), inside(now)
	}
	all := s.span
	if margin, _ := r.margin(s.nodes[0].start); !r.f.lines() {
		now = indented(now, margin, r.unit())
	}
	if _, alone := r.margin(all.start); alone {
		all.start = r.starts[r.line(all.start)-1]
	} else {
		now = strings.TrimLeft(now, " \t")
	}
	// The lines of a list are changed one by one, so that what is remarked between them stays.
	list := slices.ContainsFunc(s.answers, func(a answered) bool { return strings.Contains(r.source[a.start:a.end], "\n") })
	changes, fits := r.exchanged(s, now)
	if fits && !list {
		return changes
	}
	if text, line := threaded(r.source[all.start:all.end], strings.Repeat(" ", s.start-all.start)+r.bare(s), was, now); line {
		now = text
	} else if fits {
		return changes
	}
	// Blanks at the end of a line are what is left of a value that was empty.
	if rest := strings.TrimLeft(r.source[all.end:], " \t"); rest == "" || rest[0] == '\n' {
		all.end = len(r.source) - len(rest)
	}
	if r.f.Syntax != "json" && scan(now).joins(len(now)) && !r.blank(r.line(all.end)+1) {
		now += "\n"
	}
	return []change{{all, now}}
}

// exchanged is the changes that put other answers where those of a part of a text are, if that is all
// that it takes for it to say something.
func (r *reading) exchanged(s *spot, now string) ([]change, bool) {
	if s.strange {
		return nil, false
	}
	fresh, _, fits := s.phrase.find(now)
	if s.inner {
		fresh, _, fits = s.phrase.inner.find(now)
	}
	if !fits {
		return nil, false
	}
	var changes []change
	for _, old := range s.answers {
		i := slices.IndexFunc(fresh, func(a answered) bool { return a.field == old.field && a.escaped == old.escaped })
		with := now[fresh[i].start:fresh[i].end]
		quote := r.source[max(old.start-1, 0):old.start]
		if r.f.quotes(quote+outside(r.source[old.start:old.end])+quote) && !r.f.quotes(quote+outside(with)+quote) {
			return nil, false
		}
		if with != r.source[old.start:old.end] {
			changes = append(changes, change{old.span, with})
		}
	}
	return changes, true
}

// threaded is a part of a text that has the lines of one thing, with those changed that are not the
// same in another. Between them there may be empty lines and remarks, which stay: they are not in what
// is bare. It does not fit if there is anything else.
func threaded(there, bare, was, now string) (string, bool) {
	squeezed := func(lines string) (all []string) {
		for line := range strings.SplitSeq(lines, "\n") {
			all = append(all, strings.Join(strings.Fields(line), " "))
		}
		return all
	}
	lines, has := strings.Split(there, "\n"), squeezed(bare)
	a := squeezed(was)
	fresh, b := strings.Split(now, "\n"), squeezed(now)

	at := make([]int, len(a)) // the line that each is on
	n := 0
	for i, line := range a {
		for n < len(has) && has[n] != line {
			if has[n] != "" {
				return "", false
			}
			n++
		}
		if n == len(has) {
			return "", false
		}
		at[i] = n
		n++
	}
	if strings.TrimSpace(strings.Join(has[n:], "")) != "" {
		return "", false
	}

	// A line that is new goes as far in as one that stays and is made to go as far in as it, or else by
	// as much further than the nearest as it is made to. In YAML it would belong to another otherwise.
	keeps := common(a, b)
	level := func(line string, near int) string {
		own := margin(line)
		by := -1
		for d := range len(keeps) {
			for _, n := range []int{near - 1 - d, near + d} {
				if n < 0 || n >= len(keeps) {
					continue
				}
				if margin(fresh[keeps[n][1]]) == own {
					return margin(lines[at[keeps[n][0]]]) + line[len(own):]
				}
				if by < 0 {
					by = n
				}
			}
		}
		if by < 0 {
			return line
		}
		there, made := margin(lines[at[keeps[by][0]]]), margin(fresh[keeps[by][1]])
		if rest, further := strings.CutPrefix(own, made); further {
			return there + rest + line[len(own):]
		}
		return there[:max(0, len(there)-max(0, len(made)-len(own)))] + line[len(own):]
	}

	var out []string
	next := 0 // the first of those that are there which has not been dealt with
	i, j := 0, 0
	for near, both := range append(slices.Clone(keeps), [2]int{len(a), len(b)}) {
		for ; i < both[0]; i++ {
			out = append(out, lines[next:at[i]]...)
			next = at[i] + 1
		}
		for _, line := range fresh[j:both[1]] {
			out = append(out, level(line, near))
		}
		if j = both[1] + 1; i < len(a) {
			out = append(out, lines[next:at[i]+1]...)
			next = at[i] + 1
			i++
		}
	}
	return strings.Join(append(out, lines[next:]...), "\n"), true
}

func margin(line string) string { return line[:len(line)-len(strings.TrimLeft(line, " \t"))] }

// common is which lines two texts have in common in the same order: the place of each in the one and
// in the other. It is as many as there can be, unless too much lies between the first that differ and
// the last.
func common(a, b []string) [][2]int {
	var both [][2]int
	head := 0
	for ; head < min(len(a), len(b)) && a[head] == b[head]; head++ {
		both = append(both, [2]int{head, head})
	}
	tail := 0
	for tail < min(len(a), len(b))-head && a[len(a)-1-tail] == b[len(b)-1-tail] {
		tail++
	}

	x, y := a[head:len(a)-tail], b[head:len(b)-tail]
	if len(x)*len(y) <= 1<<20 {
		most := make([][]int, len(x)+1) // from each place on
		for i := range most {
			most[i] = make([]int, len(y)+1)
		}
		for i, line := range slices.Backward(x) {
			for j, other := range slices.Backward(y) {
				if most[i][j] = max(most[i+1][j], most[i][j+1]); line == other {
					most[i][j] = most[i+1][j+1] + 1
				}
			}
		}
		for i, j := 0, 0; i < len(x) && j < len(y); {
			switch {
			case x[i] == y[j]:
				both = append(both, [2]int{head + i, head + j})
				i, j = i+1, j+1
			case most[i+1][j] >= most[i][j+1]:
				i++
			default:
				j++
			}
		}
	}
	for ; tail > 0; tail-- {
		both = append(both, [2]int{len(a) - tail, len(b) - tail})
	}
	return both
}
