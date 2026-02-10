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

// answer puts in lines of a preseed or a kickstart, each where the file has one of its name
// already, and the others next to that.
func (r *reading) answer(what saying, block string, old *node) []change {
	fresh := read(r.f.Syntax, block).root.kids
	var stood []*node // what they take the place of
	if old != nil {
		stood = r.run(old)
	}

	var changes, gone []change
	var held []string // lines before the first that has a place
	kept := map[*node]bool{}
	for i, n := range fresh {
		end := len(block)
		if i+1 < len(fresh) {
			end = fresh[i+1].start
		}
		line := strings.TrimRight(block[n.start:end], " \n")
		alike := r.alike(n.key, stood)
		switch last := len(changes) - 1; {
		case len(alike) > 0:
			changes = append(changes, r.replace(alike[0], strings.Join(append(held, line), "\n")))
			held, kept[alike[0]] = nil, true
			// An installer goes by the last answer, so there must not be another.
			for _, other := range alike[1:] {
				gone, kept[other] = append(gone, r.without(other)), true
			}
		case last >= 0:
			changes[last].with += "\n" + line
		default:
			held = append(held, line)
		}
	}
	switch {
	case len(changes) > 0:
	case len(stood) > 0:
		changes, kept[stood[0]] = []change{r.replace(stood[0], block)}, true
	default:
		return []change{r.beside(r.root, what, fresh[0].key, block)}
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
	together := func(a, b, other *node) bool {
		return other.key != n.key && slices.Contains(names, other.key) &&
			r.line(a.end)+1 == r.line(b.start) && r.around(a.start) == r.around(b.start)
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

// alike is the lines that say what another one would: those it takes the place of, and any
// that every machine gets.
func (r *reading) alike(key string, stood []*node) []*node {
	var found []*node
	for _, n := range stood {
		if n.key == key {
			found = append(found, n)
		}
	}
	for _, n := range r.root.kids {
		if n.key == key && !slices.Contains(r.f.Several, key) && !slices.Contains(stood, n) && !r.within(n, "if", "for") {
			found = append(found, n)
		}
	}
	return found
}
