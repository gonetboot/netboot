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

// reading is a text of a format, with which directive says what in it.
type reading struct {
	*text
	f    *Format
	says map[*node]saying
	ours map[*block]bool // the conditions and loops that a directive puts its lines in with
	with map[string]bool // the names of lines that go with a directive which is there

	heads   []heading    // where its parts begin
	remarks map[int]bool // the lines with nothing but a comment on them, or a part of one
}

// saying is which directive something belongs to, and which of its places, both from 0.
type saying struct{ directive, place int }

// read finds the directives of a text. What two of them could have said belongs to one: the
// later in the list, which is the more particular, and before any that is repeatable.
func (f *Format) read(source string) *reading {
	r := &reading{text: read(f.Syntax, source), f: f, says: map[*node]saying{}, ours: map[*block]bool{}, with: map[string]bool{}}
	for _, b := range r.blocks {
		if names := f.tags[r.tag(b)]; names != nil {
			r.ours[b] = b.other == 0 && !slices.ContainsFunc(r.held(b), func(name string) bool { return !slices.Contains(names, name) })
		}
	}
	for i, d := range f.directives {
		for k, p := range d.places() {
			for _, path := range append([]string{p.Path}, p.AlsoIn...) {
				for _, in := range r.at(steps(path)) {
					for _, n := range in.kids {
						if _, taken := r.says[n]; r.is(n, p) && (!taken || !d.Repeatable) {
							r.says[n] = saying{i, k}
						}
					}
				}
			}
		}
	}
	r.remarks = r.remarked()
	r.heads = r.headings()
	return r
}

// is whether something is what a directive puts in a place.
func (r *reading) is(n *node, p *place) bool {
	if p.Match != nil {
		return p.Match.MatchString(r.source[n.start:n.end])
	}
	return r.f.same(n.key, p.name)
}

// same compares names, which Windows and YaST take in any letters.
func (f *Format) same(a, b string) bool {
	return a == b || f.Syntax == "xml" && strings.EqualFold(a, b)
}

// steps are the names in a path. One that ends in [] is a list of JSON.
func steps(path string) []string {
	if path == "" {
		return nil
	}
	return strings.Split(path, "/")
}

// at is what is at a path, which is mostly one thing or none.
func (r *reading) at(path []string) []*node {
	found := []*node{r.root}
	for _, step := range path {
		var next []*node
		for _, n := range found {
			for _, kid := range n.kids {
				if r.f.same(kid.key, strings.TrimSuffix(step, "[]")) {
					next = append(next, kid)
				}
			}
		}
		found = next
	}
	return found
}

// said is where a directive says what belongs in one of its places.
func (r *reading) said(what saying) []*node {
	var found []*node
	for _, n := range r.all {
		if says, any := r.says[n]; any && says == what {
			found = append(found, n)
		}
	}
	return found
}

// within is whether something is in one of these tags, which is itself in what the thing is in.
// Those of its directive are a part of the thing.
func (r *reading) within(n *node, words ...string) bool {
	for b := r.around(r.own(n).start); b != nil && b.start >= n.up.from; b = b.outer {
		if slices.Contains(words, b.word) {
			return true
		}
	}
	return false
}

// astray is where something is said in a pass of Windows in which it is not read, and
// otherwise in the right place.
func (r *reading) astray(p *place) []*node {
	path := steps(p.Path)
	pass := func(key string) bool { return slices.Contains(r.f.Order, key) }
	var found []*node
	for _, n := range r.all {
		if _, said := r.says[n]; said {
			continue
		}
		up := n.up
		for i := len(path) - 1; i >= 0 && up != nil; i-- {
			if !r.f.same(up.key, path[i]) && (!pass(up.key) || !pass(path[i])) {
				break
			}
			up = up.up
			if i == 0 && up == r.root && r.is(n, p) {
				found = append(found, n)
			}
		}
	}
	return found
}

// instead is the alternatives to a directive.
func (f *Format) instead(d *Directive) []int {
	var found []int
	for i, other := range f.directives {
		if other.InsteadOf == d.ID || d.InsteadOf == other.ID {
			found = append(found, i)
		}
	}
	return found
}
