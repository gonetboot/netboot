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

// piece is what stays together of a block that is put in: a line, or all that is between a tag
// and its end, with the remarks above it.
type piece struct {
	names []string // of its lines
	text  string
}

func pieces(syntax, block string) []piece {
	t := read(syntax, block)
	var all []piece
	at := 0
	for _, n := range t.root.kids {
		if n.start < at {
			with := &all[len(all)-1]
			with.names = append(with.names, n.key)
			continue
		}
		end := n.end
		for b := t.around(n.start); b != nil; b = b.outer {
			end = b.end
		}
		// What a filter makes one line of is on one here too.
		if rest := strings.IndexByte(t.plain[end:], '\n'); rest >= 0 {
			end += rest
		} else {
			end = len(block)
		}
		all = append(all, piece{[]string{n.key}, strings.TrimLeft(strings.TrimRight(block[at:end], " \n"), "\n")})
		at = end
	}
	return all
}

// under is some pieces one under the other. One that ends in a tag has an empty line after it,
// or it would take the next one with it.
func under(all []string) string {
	var out strings.Builder
	for i, one := range all {
		if i > 0 {
			out.WriteByte('\n')
			if before := all[i-1]; scan(before).joins(len(before)) {
				out.WriteByte('\n')
			}
		}
		out.WriteString(one)
	}
	return out.String()
}

// answer puts in lines of a preseed or a kickstart, each where the file has one of its name
// already, and the others next to that.
func (r *reading) answer(what saying, block string, old *node) []change {
	fresh := pieces(r.f.Syntax, block)
	var stood []*node // what they take the place of
	if old != nil {
		stood = r.run(old)
	}

	type put struct {
		instead *node
		all     []string
	}
	var puts []*put
	var gone []change
	var held []string // pieces before the first that has a place
	of, kept := map[string]*put{}, map[*node]bool{}
	for _, p := range fresh {
		alike, name := r.alike(p.names, stood), p.names[0]
		switch {
		case of[name] != nil: // Several of one name are one after the other, such as partitions.
			of[name].all = append(of[name].all, p.text)
		case len(alike) > 0:
			of[name] = &put{alike[0], append(held, p.text)}
			puts, held, kept[alike[0]] = append(puts, of[name]), nil, true
			// An installer goes by the last answer, so there must not be another.
			for _, other := range alike[1:] {
				gone, kept[other] = append(gone, r.without(other)), true
			}
		case len(puts) > 0:
			last := puts[len(puts)-1]
			last.all = append(last.all, p.text)
		default:
			held = append(held, p.text)
		}
	}
	switch {
	case len(puts) > 0:
	case len(stood) > 0:
		puts, kept[stood[0]] = []*put{{stood[0], []string{block}}}, true
	default:
		return []change{r.beside(r.root, what, fresh[0].names[0], block)}
	}
	changes := make([]change, len(puts), len(puts)+len(gone)+len(stood))
	for i, p := range puts {
		changes[i] = r.replace(p.instead, under(p.all))
	}
	for _, n := range stood {
		if !kept[n] {
			gone = append(gone, r.without(n))
		}
	}
	return append(changes, gone...)
}

// run is the lines that a directive says together: the one it is known by, and those right
// beside it that it can say as well.
func (r *reading) run(n *node) []*node {
	says := r.says[n]
	names := r.f.said(r.f.directives[says.directive].Insert)
	kids := r.root.kids
	together := func(before, after, other *node) bool {
		a, b := r.own(before), r.own(after)
		return other.key != n.key && slices.Contains(names, other.key) &&
			(a == b || r.line(a.end)+1 == r.line(b.start)) && r.around(a.start) == r.around(b.start)
	}
	first := slices.Index(kids, n)
	last := first
	for first > 0 && together(kids[first-1], kids[first], kids[first-1]) {
		first--
	}
	for last+1 < len(kids) && together(kids[last], kids[last+1], kids[last+1]) {
		last++
	}
	return kids[first : last+1]
}

// alike is the lines that say what others of these names would: those they take the place of,
// and any that every machine gets.
func (r *reading) alike(names []string, stood []*node) []*node {
	var found []*node
	for _, n := range stood {
		if slices.Contains(names, n.key) {
			found = append(found, n)
		}
	}
	for _, n := range r.root.kids {
		if slices.Contains(names, n.key) && !slices.Contains(r.f.Several, n.key) && !slices.Contains(stood, n) && !r.within(n, "if", "for") {
			found = append(found, n)
		}
	}
	return found
}
