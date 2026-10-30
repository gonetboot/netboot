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
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/variables"
)

// Problem is something that an installer stops at or passes over. It says so in the middle of
// an install, or not at all.
type Problem struct {
	Title, More string
	Line        int  // 0 for the text as a whole
	Also        int  // another line that it is about, or 0
	Stops       bool // whether no install gets past it. Otherwise it only looks wrong

	// Mend is the ID of the directive that puts it right when it is put in, and Fix the change that
	// does, where one of them is known.
	Mend string
	Fix  *Edit
}

// most is how many problems of a kind are looked for. Nobody reads on that far.
const most = 100

func checkSize(source string) error {
	if len(source) > models.BodySize {
		return apierr.TooLarge("A file is at most %d KB long.", models.BodySize>>10)
	}
	return nil
}

// problems are all that is wrong with a text that can be read.
func (r *reading) problems() []Problem {
	found := slices.Concat(r.missing(), r.twice(), r.misplaced(), r.unheard(), r.refused(), r.renamed(), r.unended(), r.joined())
	slices.SortStableFunc(found, func(a, b Problem) int { return a.Line - b.Line })
	return found
}

// name is what a directive is called where it does not matter which of two ways it is: by the
// question that both of them answer.
func (f *Format) name(d *Directive) string {
	if d.InsteadOf != "" {
		i := slices.IndexFunc(f.directives, func(other *Directive) bool { return other.ID == d.InsteadOf })
		d = f.directives[i]
	}
	if d.Question != "" {
		return d.Question
	}
	return d.Label
}

// missing is what is needed and nowhere to be found.
func (r *reading) missing() []Problem {
	var found []Problem
	for i, d := range r.f.directives {
		there := len(r.said(saying{i, 0})) + len(r.astray(&d.place))
		for _, other := range r.f.instead(d) {
			there += len(r.said(saying{other, 0}))
		}
		if d.Required && there == 0 && !r.any(d.Unless) {
			found = append(found, Problem{
				Title: "“" + r.f.name(d) + "” is missing",
				More:  "The installer stops without it, or stops to ask.",
				Stops: true,
				Mend:  d.ID,
			})
		}
	}
	return found
}

// any is whether something in the file is said like this.
func (r *reading) any(like *regexp.Regexp) bool {
	return like != nil && slices.ContainsFunc(r.all, func(n *node) bool {
		return like.MatchString(r.source[n.start:n.end])
	})
}

// twice is what a file says again, or as well as its alternative. What is in a condition does
// not count, because a machine mostly gets one of several.
func (r *reading) twice() []Problem {
	type place struct {
		in *node
		saying
		key string
	}
	first := map[place]*node{}
	var found []Problem
	for _, n := range r.all {
		says, any := r.says[n]
		if !any || r.within(n, "if", "for") || len(found) == most {
			continue
		}
		d := r.f.directives[says.directive]
		several := d.Repeatable || slices.Contains(r.f.Several, n.key)
		if before := first[place{n.up, says, n.key}]; before != nil && !several {
			also := r.line(before.start)
			found = append(found, Problem{
				Title: "“" + d.Label + "” is set more than once",
				More:  fmt.Sprintf("Also on line %d.", also),
				Line:  r.line(n.start),
				Also:  also,
			})
		}
		for _, i := range r.f.instead(d) {
			before := first[place{n.up, saying{i, says.place}, ""}]
			if before != nil && (!several || before.key != n.key) {
				also := r.line(before.start)
				found = append(found, Problem{
					Title: "“" + r.f.name(d) + "” is set in two ways",
					More:  fmt.Sprintf("“%s” is on line %d, and a machine can only have one of them.", r.f.directives[i].Label, also),
					Line:  r.line(n.start),
					Also:  also,
				})
			}
		}
		for _, key := range []string{n.key, ""} {
			if at := (place{n.up, says, key}); first[at] == nil {
				first[at] = n
			}
		}
	}
	return found
}

// misplaced is what stands in a pass of Windows that does not read it.
func (r *reading) misplaced() []Problem {
	pass := func(steps []string) string {
		for _, step := range steps {
			if slices.Contains(r.f.Order, step) {
				return "<" + opening(step) + ">"
			}
		}
		return ""
	}
	var found []Problem
	for _, d := range r.f.directives {
		for _, p := range d.places() {
			for _, n := range r.astray(p) {
				var in []string
				for up := n.up; up != nil; up = up.up {
					in = append(in, up.key)
				}
				if !d.Repeatable && len(found) < most {
					found = append(found, Problem{
						Title: "“" + d.Label + "” is not where it is read",
						More:  fmt.Sprintf("It is in %s, and belongs in %s.", pass(in), pass(steps(p.Path))),
						Line:  r.line(n.start),
						Mend:  d.ID,
					})
				}
			}
		}
	}
	return found
}

// unheard is a name where the installer knows all there are, and not this one.
func (r *reading) unheard() []Problem {
	var found []Problem
	for _, k := range r.f.Known {
		check := func(n *node, name string) {
			known := func(other string) bool { return r.f.same(name, other) }
			// One that an expression gives, or a part of it, is not known here either.
			if name == "" || strings.Contains(name, "{{") || slices.ContainsFunc(k.Names, known) || len(found) == most {
				return
			}
			about := Problem{Title: fmt.Sprintf(k.Message, name), More: k.Detail, Line: r.line(n.start)}
			if nearest := Nearest(name, k.Names); nearest != "" {
				about.More = "The nearest is " + nearest + ". " + about.More
				about.Fix = r.fix(r.called(n, name, nearest)...)
			}
			found = append(found, about)
		}
		if element, attribute, any := strings.Cut(k.Where, "."); any {
			for _, n := range r.all {
				if name, any := strings.CutPrefix(n.key, element+"["+attribute+"="); any {
					check(n, strings.TrimSuffix(name, "]"))
				}
			}
			continue
		}
		for _, in := range r.at(steps(k.Where)) {
			for _, n := range in.kids {
				check(n, n.key)
			}
		}
	}
	return found
}

// fix is what some changes to a text make of it.
func (r *reading) fix(changes ...change) *Edit {
	edit := difference(r.source, r.apply(changes))
	return &edit
}

// called is the changes that give something another name. An element has its own at its end again.
func (r *reading) called(n *node, name, now string) []change {
	first := n.start + strings.Index(r.source[n.start:n.end], name)
	changes := []change{{span{first, first + len(name)}, now}}
	if last := n.start + strings.LastIndex(r.source[n.start:n.end], "</"+name); n.key == name && last > first {
		changes = append(changes, change{span{last + len("</"), last + len("</"+name)}, now})
	}
	return changes
}

// refused is what newer installers stop at.
func (r *reading) refused() []Problem {
	var found []Problem
	for _, n := range r.all {
		for _, one := range r.f.Refused {
			if !one.Match.MatchString(r.source[n.start:n.end]) || len(found) == most {
				continue
			}
			about := Problem{Title: one.Message, More: one.Detail, Line: r.line(n.start), Stops: true}
			if one.Needless {
				about.Fix = r.fix(r.without(n))
			}
			if says := r.says[n]; one.Reset {
				usual, err := answers(r.f.directives[says.directive].Fields, nil)
				if err == nil {
					var after string
					after, err = r.put(says, n, usual)
					edit := difference(r.source, after)
					about.Fix = &edit
				}
				if err != nil {
					about.Fix = nil // It cannot fail, as the tests of all defaults show.
				}
			}
			found = append(found, about)
		}
	}
	return found
}

var zone = regexp.MustCompile(`[A-Za-z0-9_+/-]+`)

// renamed is a time zone by a name that it had once, also where that is only what is meant when a
// machine has none.
func (r *reading) renamed() []Problem {
	var found []Problem
	for i, d := range r.f.directives {
		if !r.f.NoOldZones || d.ID != "timezone" {
			continue
		}
		for _, n := range r.said(saying{i, 0}) {
			for _, at := range zone.FindAllStringIndex(r.source[n.start:n.end], -1) {
				name := r.source[n.start+at[0] : n.start+at[1]]
				if now := variables.Zone(name); now != name && len(found) < most {
					found = append(found, Problem{
						Title: name + " is an old name of a time zone",
						More:  "Debian 13, Ubuntu 24.04 and newer ones no longer know it. It is called " + now + " now.",
						Line:  r.line(n.start),
						Fix:   r.fix(change{span{n.start + at[0], n.start + at[1]}, now}),
					})
				}
			}
		}
	}
	return found
}

// Nearest is which of some names somebody may have meant who wrote another, or nothing.
func Nearest(name string, names []string) string {
	nearest, least := "", len(name)/4+2
	for _, other := range names {
		if len(other)-len(name) < least && len(name)-len(other) < least {
			if steps := distance(name, other); steps < least {
				nearest, least = other, steps
			}
		}
	}
	return nearest
}

// distance is how many letters have to be put in, taken out or changed to make one name of
// another.
func distance(a, b string) int {
	row := make([]int, len(b)+1)
	for i := range row {
		row[i] = i
	}
	for i := range len(a) {
		corner := row[0]
		row[0]++
		for j := range len(b) {
			change := corner
			if a[i] != b[j] {
				change++
			}
			corner = row[j+1]
			row[j+1] = min(change, row[j]+1, row[j+1]+1)
		}
	}
	return row[len(b)]
}

// unended is what is wrong with the sections of a kickstart. Where they are in a condition,
// one end may be that of two of them.
func (r *reading) unended() []Problem {
	if r.f.Syntax != "kickstart" {
		return nil
	}
	var found []Problem
	any := false // section so far
	late := 0    // commands after one
	for _, n := range r.root.kids {
		about := Problem{Line: r.line(n.start), Stops: true}
		switch sure := !r.within(n, "if", "for"); {
		case sections[n.key]:
			any = true
			if n.from >= 0 || !sure {
				continue
			}
			about.Title = n.key + " has no %end"
			about.More = "All that comes after it is read as a part of it."
			about.Fix = r.fix(change{span{n.end, n.end}, "\n%end"})
		case n.key == "%end":
			if !sure {
				continue
			}
			about.Title = "This %end ends nothing"
			about.More = "There is no section before it that has not ended."
			about.Fix = r.fix(r.without(n))
		case any:
			if late++; late > 1 {
				continue // Mostly it is the order of the whole file.
			}
			about.Title = n.key + " comes after a section"
			about.More = "Commands go before the first section, such as %packages."
			about.Stops = false
		default:
			continue
		}
		if found = append(found, about); len(found) == most {
			break
		}
	}
	if late > 1 {
		first := slices.IndexFunc(found, func(p Problem) bool { return !p.Stops })
		found[first].More += fmt.Sprintf(" This one and %d more come after it.", late-1)
	}
	return found
}

// joined is a line that takes the next one with it, where that makes something else of both.
func (r *reading) joined() []Problem {
	if r.f.Syntax == "xml" || r.f.Syntax == "json" {
		return nil
	}
	var found []Problem
	for i, start := range r.starts[1:] {
		if r.plain[start-1] == '\n' && r.joins(start-1) && !r.blank(i+2) && len(found) < most {
			found = append(found, Problem{
				Title: "The next line becomes a part of this one",
				More:  "A tag at the end of a line takes the line break with it. Leave an empty line after it.",
				Line:  i + 1,
				Stops: true,
				Fix:   r.fix(change{span{start, start}, "\n"}),
			})
		}
	}
	return found
}
