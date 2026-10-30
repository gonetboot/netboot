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
)

// Reading is what a text says, and what is wrong with it.
type Reading struct {
	Settings []Setting // in the order of the text
	Parts    []Part    // which are all of it
	Notes    []Lines   // that are only there for people
	ByHand   []Lines   // that say something which no directive knows
	Problems []Problem // those with the whole of it first, and then by line

	// Unreadable is whether no installer can make anything of it. Why that is so is the only
	// problem then, and where anything is in it is a guess.
	Unreadable bool
}

// Setting is a directive as a text has it.
type Setting struct {
	ID string

	// Lines are all that it is on. It is known by those that come first here, which need not be the
	// first in the text.
	Lines []Lines

	// Values are the answers that it was made with. There are none if it says what nobody could make
	// with the directive.
	Values map[string]string

	// Within is the condition or the loop that it is in, if it is in one.
	Within *Within
}

// Within is what is round a setting: {% if … %}, the other branch of that, or {% for … %}.
type Within struct {
	Word string // if, elif, else or for
	Says string // the rest of the tag, and of else that of its if, unless there is an elif between
	Line int
}

// Read says what a text has of each directive, and what is wrong with it.
func (f *Format) Read(source string) (Reading, error) {
	if err := checkSize(source); err != nil {
		return Reading{}, err
	}
	r := f.read(unix(source))
	all, taken, err := r.settings()
	if err != nil {
		return Reading{}, err
	}
	found := Reading{Settings: make([]Setting, len(all)), Parts: r.parts(all), Notes: r.notes()}
	for i, s := range all {
		found.Settings[i] = Setting{ID: f.directives[s.directive].ID, Lines: s.lines(r), Values: s.values, Within: r.branch(s.at)}
	}
	if flaw := r.malformed(); flaw != nil {
		found.Problems, found.Unreadable = []Problem{*flaw}, true
		return found, nil
	}
	found.ByHand, found.Problems = r.byHand(all, taken), r.problems()
	return found, nil
}

// unix is a text without the carriage returns that Windows ends its lines with.
func unix(source string) string { return strings.ReplaceAll(source, "\r\n", "\n") }

// lines are all that a setting is on, with those that it is known by first.
func (s *setting) lines(r *reading) []Lines {
	var all []Lines
	for _, spot := range slices.Concat(append(slices.Clone(s.places), s.with)...) {
		one := Lines{r.line(spot.start), r.line(spot.end)}
		if last := len(all) - 1; last >= 0 && all[last].To+1 >= one.From && all[last].From <= one.From {
			all[last].To = max(all[last].To, one.To)
			continue
		}
		all = append(all, one)
	}
	at := r.line(s.at.start)
	slices.SortStableFunc(all, func(a, b Lines) int {
		switch first := func(l Lines) bool { return l.From <= at && l.To >= at }; {
		case first(a) == first(b):
			return a.From - b.From
		case first(a):
			return -1
		}
		return 1
	})
	return all
}

var tagSays = regexp.MustCompile(`(?s)^\{%[-+]?\s*\w+\s*(.*?)\s*[-+]?%\}$`)

// branch is what is right round something that is not its directive's.
func (r *reading) branch(n *node) *Within {
	tags := r.branches(r.own(n).start)
	if len(tags) == 0 {
		return nil
	}
	last := tags[len(tags)-1]
	in := &Within{Word: last.word, Line: r.line(last.start)}
	if last.word != "else" || len(tags) == 2 {
		of := tags[max(0, len(tags)-2)]
		if last.word != "else" {
			of = last
		}
		in.Says = tagSays.FindStringSubmatch(r.source[of.start:of.end])[1]
	}
	return in
}

// branches are the tags of the innermost condition or loop round a place, up to that which the place
// comes after.
func (r *reading) branches(at int) []tag {
	b := r.around(at)
	for b != nil && b.word != "if" && b.word != "for" {
		b = b.outer
	}
	if b == nil {
		return nil
	}
	var all []tag
	depth := 0
	for _, t := range r.tags {
		if t.start < b.start || t.start >= at {
			continue
		}
		word, ends := strings.CutPrefix(t.word, "end")
		switch {
		case ends && slices.Contains(paired, word):
			depth--
		case slices.Contains(paired, t.word):
			depth++
		}
		if t.start == b.start || depth == 1 && (t.word == "elif" || t.word == "else") {
			all = append(all, t)
		}
	}
	return all
}

// branched is where the branch begins that a place is in, or -1. What is in two of them is for
// different machines.
func (r *reading) branched(at int) int {
	if tags := r.branches(at); len(tags) > 0 {
		return tags[len(tags)-1].start
	}
	return -1
}
