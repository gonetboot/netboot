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

// Lines are some lines of a text, from the one to the other, both from 1.
type Lines struct{ From, To int }

// Part is a stretch of a text that is about one thing, such as the network. All of a text is in one.
type Part struct {
	Lines

	// Title is as the text has it, whose heading is the first few of the lines, or else the label of
	// the section that it is about. A part that nothing is known of has no section.
	Title   string
	Heading int
	Section string

	// Offers are the sections that whatever else there is of is offered in.
	Offers []string
}

// What a part is called that has no heading and is about no section.
const (
	aboutTheFile = "About this file"
	byHand       = "Written by hand"
)

var (
	headings = []*regexp.Regexp{
		regexp.MustCompile(`^#{2,}\s*([^\s#].*?)\s*#*$`),                    // ### Network ####
		regexp.MustCompile(`^#+\s*[-=*~]{2,}\s*([^\s\-=*~].*?)\s*[-=*~]+$`), // # --- Network ---
	}
	ruler = regexp.MustCompile(`^#[-=*~#\s]*[-=*~#]{5,}$`)
)

// heading is where a part of a text begins, and what the text calls it.
type heading struct {
	line, lines int
	title       string
}

// headings are the comments that say what comes after them. More than one such line together is
// somebody's way to write a note.
func (r *reading) headings() []heading {
	on := map[int]string{}
	for _, c := range r.comments {
		if _, alone := r.margin(c.start); alone && r.f.Syntax != "xml" {
			on[r.line(c.start)] = strings.TrimSpace(r.source[c.start:c.end])
		}
	}
	titled := func(line int) string {
		for _, like := range headings {
			if m := like.FindStringSubmatch(on[line]); m != nil && !ruler.MatchString(on[line]) && len(m[1]) <= 60 {
				return strings.TrimRight(m[1], ":. ")
			}
		}
		return ""
	}
	var found []heading
	for line := 1; line <= len(r.starts); line++ {
		if ruler.MatchString(on[line]) && ruler.MatchString(on[line+2]) && !ruler.MatchString(on[line+1]) {
			if title := strings.Trim(on[line+1], "#-=*~: \t"); title != "" {
				found = append(found, heading{line, 3, title})
				line += 2
				continue
			}
		}
		if title := titled(line); title != "" && titled(line-1) == "" && titled(line+1) == "" {
			found = append(found, heading{line, 1, title})
		}
	}
	return found
}

// headed is whether a line is a heading, or a part of one.
func (r *reading) headed(line int) bool {
	i, begins := slices.BinarySearchFunc(r.heads, line, func(h heading, line int) int { return h.line - line })
	return begins || i > 0 && line < r.heads[i-1].line+r.heads[i-1].lines
}

// about is the section that a heading is of, by its words, or "".
func (f *Format) about(title string) string {
	for _, s := range f.Sections {
		if strings.EqualFold(title, s.Label) || strings.EqualFold(title, s.ID) {
			return s.ID
		}
	}
	for _, s := range f.Sections {
		names := append(telling(s.Label), s.ID)
		for _, word := range telling(title) {
			if slices.ContainsFunc(names, func(name string) bool { return strings.HasPrefix(name, word) || strings.HasPrefix(word, name) }) {
				return s.ID
			}
		}
	}
	return ""
}

var (
	words = regexp.MustCompile(`[a-z]{4,}`)
	vague = []string{"after", "before", "configuration", "first", "install", "installation", "installer", "installs", "options", "settings", "system", "that", "this", "with"}
)

// telling is the words of a heading that say what it is about.
func telling(title string) []string {
	return slices.DeleteFunc(words.FindAllString(strings.ToLower(title), -1), func(word string) bool { return slices.Contains(vague, word) })
}

// parts cuts a text up: at its headings, and where it has none, where what it says is of another
// section than what is before that.
func (r *reading) parts(all []*setting) []Part {
	if strings.TrimSpace(r.source) == "" {
		return nil
	}
	last := len(r.starts)
	if last > 1 && r.starts[last-1] == len(r.source) {
		last-- // Nothing is on it, not even an empty line.
	}
	var parts []Part
	first := last + 1
	if len(r.heads) > 0 {
		first = r.heads[0].line
	}
	about := r.leading(first)
	if about > 0 {
		parts = append(parts, Part{Lines: Lines{1, about}, Title: aboutTheFile})
	}
	left := all
	cut := func(from, to int, head heading) {
		n := 0
		for n < len(left) && r.line(left[n].at.start) <= to {
			n++
		}
		parts = append(parts, r.cutUp(Lines{from, to}, head, left[:n])...)
		left = left[n:]
	}
	if about+1 < first {
		cut(about+1, first-1, heading{})
	}
	for i, h := range r.heads {
		to := last
		if i+1 < len(r.heads) {
			to = r.heads[i+1].line - 1
		}
		cut(h.line, to, h)
	}
	r.offer(parts, all)
	return parts
}

// leading is how many lines of a text are what somebody says about it before it begins, up to its
// first heading. With them go the empty ones after them.
func (r *reading) leading(first int) int {
	said, line := 0, 1
	if r.f.Syntax == "xml" && strings.HasPrefix(strings.TrimSpace(r.source), "<?") {
		line = 2
	}
	for _, c := range r.comments {
		from, to := r.line(c.start), r.line(c.end)
		if from != line || to >= first {
			break
		}
		said, line = said+to-from+1, to+1
	}
	// One line, or a few right above a command, is about what comes after it.
	begins := line < first && !r.blank(line) && r.f.lines()
	if said < 2 || begins && said < 5 {
		return 0
	}
	for line < first && r.blank(line) {
		line++
	}
	return line - 1
}

// cutUp is the parts that some lines are in, with the settings that are here. Those under a heading
// are one, unless it is that of a whole file.
func (r *reading) cutUp(in Lines, head heading, here []*setting) []Part {
	sections := map[string]int{}
	for _, s := range here {
		sections[r.f.directives[s.directive].Section]++
	}
	part := Part{Lines: in, Title: head.title, Heading: head.lines}
	if len(here) == 0 {
		if part.Section = r.f.about(head.title); part.Title == "" {
			part.Title = byHand
		}
		return []Part{part}
	}
	if head.title != "" && len(sections) <= 3 {
		part.Section = r.f.about(head.title)
		for _, s := range here {
			section := r.f.directives[s.directive].Section
			if sections[part.Section] == 0 || part.Section != r.f.about(head.title) && sections[section] > sections[part.Section] {
				part.Section = section
			}
		}
		return []Part{part}
	}

	var parts []Part
	for i, s := range here {
		section := r.f.directives[s.directive].Section
		if i > 0 && section == part.Section {
			continue
		}
		if i > 0 {
			line := r.begins(s, here[i-1])
			if line <= part.From {
				continue // It is on a line with the one before.
			}
			part.To = line - 1
			parts = append(parts, part)
			part = Part{Lines: Lines{line, in.To}}
		}
		if part.Section = section; part.Title == "" {
			part.Title = r.f.label(section)
		}
	}
	return append(parts, part)
}

func (f *Format) label(section string) string {
	for _, s := range f.Sections {
		if s.ID == section {
			return s.Label
		}
	}
	return ""
}

// begins is the line that a part begins on with a setting: that of the first thing round it which
// does not hold the one before as well, or of the comments right above that.
func (r *reading) begins(s, before *setting) int {
	at := r.own(s.at).start
	for more := true; more; {
		more = false
		out := func(all span) {
			if all.start < at && all.start > before.at.start {
				at, more = all.start, true
			}
		}
		for b := r.around(at); b != nil; b = b.outer {
			out(b.span)
		}
		for n := s.at.up; n != r.root; n = n.up {
			out(r.own(n))
		}
	}
	ended := 0
	for _, one := range before.places[0] {
		ended = max(ended, r.line(one.end))
	}
	line := r.line(at)
	for line > ended+1 && r.remarks[line-1] {
		line--
	}
	return line
}

// remarked are the lines on which there is nothing before a comment, or before the rest of one.
func (r *reading) remarked() map[int]bool {
	found := map[int]bool{}
	mark := func(all span) {
		for line := r.line(all.start); line <= len(r.starts) && r.starts[line-1] < all.end; line++ {
			words := r.on(line)
			at := r.starts[line-1] + len(words) - len(strings.TrimLeft(words, " \t"))
			found[line] = found[line] || at >= all.start && at < all.end
		}
	}
	for _, c := range r.comments {
		mark(c)
	}
	for _, t := range r.tags {
		if t.kind == '#' {
			mark(t.span)
		}
	}
	return found
}

// offer says where more of each section belongs: in the part whose heading says so, or else in the
// one with the most of it.
func (r *reading) offer(parts []Part, all []*setting) {
	has := map[string][]int{} // how much of each section, by the part
	in := 0
	for _, s := range all {
		for r.line(s.at.start) > parts[in].To {
			in++
		}
		section := r.f.directives[s.directive].Section
		if has[section] == nil {
			has[section] = make([]int, len(parts))
		}
		has[section][in]++
	}
	headed := map[string]int{} // which part's heading is about it
	for i, p := range slices.Backward(parts) {
		if p.Heading > 0 {
			headed[r.f.about(p.Title)] = i
		}
	}
	for _, s := range r.f.Sections {
		to, any := headed[s.ID]
		if here := has[s.ID]; !any && here != nil {
			to, any = slices.Index(here, slices.Max(here)), true
		}
		if any {
			parts[to].Offers = append(parts[to].Offers, s.ID)
		}
	}
}

// notes are the lines on which there is only what somebody remarks, but for headings.
func (r *reading) notes() []Lines {
	var found []Lines
	for line := 1; line <= len(r.starts); line++ {
		if r.remarks[line] && !r.headed(line) {
			found = append(found, Lines{line, line})
		}
	}
	return together(found)
}

// byHand are the lines that no directive knows, but for those which something that one knows is on.
func (r *reading) byHand(all []*setting, taken map[*node]bool) []Lines {
	var ours []Lines
	for _, s := range all {
		ours = append(ours, s.lines(r)...)
	}
	known := map[*node]bool{}
	for n := range r.says {
		known[n] = true
	}
	for n := range taken {
		known[n] = true
	}
	holds := map[*node]bool{} // something that is known
	for n := range known {
		for up := n.up; up != nil; up = up.up {
			holds[up] = true
		}
	}

	var found []Lines
	add := func(all span) {
		one := Lines{r.line(all.start), r.line(all.end)}
		if !slices.ContainsFunc(ours, func(l Lines) bool { return l.From <= one.To && l.To >= one.From }) {
			found = append(found, one)
		}
	}
	var look func(in *node)
	look = func(in *node) {
		for _, n := range in.kids {
			switch {
			case known[n]:
			case holds[n] || r.leads(n) && len(n.kids) > 0:
				look(n)
			case !r.leads(n):
				add(r.own(n))
			}
		}
	}
	look(r.root)

	for _, t := range r.tags {
		if t.word != "include" || r.around(t.start) != nil {
			continue
		}
		if !slices.ContainsFunc(r.root.kids, func(n *node) bool { return t.start >= n.start && t.end <= n.end }) {
			add(t.span)
		}
	}
	return together(found)
}

// together is lines in their order, and as one where they are one after the other.
func together(some []Lines) []Lines {
	slices.SortFunc(some, func(a, b Lines) int { return a.From - b.From })
	var all []Lines
	for _, one := range some {
		if last := len(all) - 1; last >= 0 && all[last].To+1 >= one.From {
			all[last].To = max(all[last].To, one.To)
			continue
		}
		all = append(all, one)
	}
	return all
}

// leads is whether something is on the way to where a directive goes.
func (r *reading) leads(n *node) bool {
	var path []string
	for ; n != r.root; n = n.up {
		path = append([]string{n.key}, path...)
	}
	for _, d := range r.f.directives {
		for _, p := range d.places() {
			to := steps(p.Path)
			if len(to) >= len(path) && slices.EqualFunc(to[:len(path)], path, func(a, b string) bool { return r.f.same(strings.TrimSuffix(a, "[]"), b) }) {
				return true
			}
		}
	}
	return false
}
