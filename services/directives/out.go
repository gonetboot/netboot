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
	"slices"
	"strings"
)

// out takes some parts of a text out, and whatever has nothing else in it than those.
func (r *reading) out(gone []span) []change {
	gone = r.emptied(gone)
	changes := make([]change, 0, len(gone))
	for _, all := range gone {
		if r.f.Syntax == "json" {
			comma, after := r.comma(all, gone)
			if after {
				all.end = comma.end
			} else if comma.end > 0 {
				changes = append(changes, change{comma, ""})
			}
		}
		changes = append(changes, r.cut(all))
	}
	return changes
}

// comma is the one that goes with a member of an object or a list: that after it, or for the last
// that there is, the one after the nearest before it that stays.
func (r *reading) comma(all span, gone []span) (comma span, after bool) {
	at := func(end int) span {
		next := end + len(r.plain[end:]) - len(strings.TrimLeft(r.plain[end:], " \t\n"))
		if strings.HasPrefix(r.plain[next:], ",") {
			return span{next, next + 1}
		}
		return span{}
	}
	if comma = at(all.end); comma.end > 0 {
		return comma, true
	}
	i := slices.IndexFunc(r.all, func(n *node) bool { return n.start == all.start })
	if i < 0 {
		return span{}, false
	}
	for _, n := range slices.Backward(r.all[i].up.kids) {
		if n.start < all.start && !slices.Contains(gone, n.span) {
			return at(n.end), false
		}
	}
	return span{}, false
}

// emptied is some parts that go with all that has nothing in it without them: things that hold them,
// and conditions round them. What a file is in as a whole stays.
func (r *reading) emptied(gone []span) []span {
	holds := func(all, one span) bool { return one.start >= all.start && one.end <= all.end }
	empty := func(in span) bool {
		at, any := in.start, false
		for _, one := range gone {
			if holds(in, one) {
				if !r.idle(at, one.start) {
					return false
				}
				at, any = max(at, one.end), true
			}
		}
		return any && r.idle(at, in.end)
	}
	take := func(all span) {
		gone = slices.DeleteFunc(gone, func(one span) bool { return holds(all, one) })
		gone = append(gone, all)
		sortSpans(gone)
	}
	gone = slices.Clone(gone)
	sortSpans(gone)
	for more := true; more; {
		more = false
		for _, b := range slices.Backward(r.blocks) {
			first, last := r.ends(b)
			if (b.word == "if" || b.word == "for") && b.other == 0 && !slices.Contains(gone, b.span) && empty(span{first, last}) {
				take(b.span)
				more = true
			}
		}
		for _, n := range slices.Backward(r.all) {
			if len(n.kids) == 0 || n.up == r.root && r.f.Syntax != "json" || slices.Contains(gone, n.span) {
				continue
			}
			in := span{n.from, n.end}
			switch {
			case r.f.Syntax == "xml":
				in.end = n.start + strings.LastIndex(r.plain[n.start:n.end], "</")
			case r.f.Syntax == "json":
				in.end--
			case n.from == n.start: // It is in a list, and begins with a dash.
				in.start = n.kids[0].start
			}
			if empty(in) {
				take(n.span)
				more = true
			}
		}
	}
	return gone
}

func sortSpans(all []span) {
	slices.SortFunc(all, func(a, b span) int { return a.start - b.start })
}

// ends are where the first tag of a block ends, and where its last begins.
func (t *text) ends(b *block) (first, last int) {
	for _, tag := range t.tags {
		if tag.start == b.start {
			first = tag.end
		}
		if tag.end == b.end {
			last = tag.start
		}
	}
	return first, last
}

// idle is whether a part of a text does nothing: it has only blanks, remarks and the tags of blocks
// in it, and in JSON commas.
func (r *reading) idle(from, to int) bool {
	if from >= to {
		return true
	}
	for _, tag := range r.tags {
		word := strings.TrimPrefix(tag.word, "end")
		if tag.start >= from && tag.end <= to && tag.kind == '%' && !slices.Contains([]string{"if", "for", "else", "elif"}, word) {
			return false
		}
	}
	for _, c := range r.comments {
		if c.start >= from && c.end <= to {
			return r.idle(from, c.start) && r.idle(c.end, to)
		}
	}
	rest := r.plain[from:to]
	if r.f.Syntax == "json" {
		rest = strings.ReplaceAll(rest, ",", "")
	}
	return strings.TrimSpace(rest) == ""
}
