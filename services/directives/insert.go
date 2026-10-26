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

	"github.com/gonetboot/netboot/apierr"
)

// insert puts a block into what a path leads to. What the file does not have of the path is
// made, round the block.
func (r *reading) insert(what saying, block string) (change, error) {
	p := r.f.directives[what.directive].places()[what.place]
	path := steps(p.Path)
	there := len(path)
	for len(r.at(path[:there])) == 0 {
		there--
	}
	key := p.name
	for i := len(path) - 1; i >= there; i-- {
		key, block = path[i], r.f.wrap(path[i], block)
	}

	in := r.at(path[:there])[0]
	list := there > 0 && strings.HasSuffix(path[there-1], "[]")
	switch {
	case r.f.Syntax == "xml" && in.from < 0: // <this/>
		margin, _ := r.margin(in.start)
		tag := strings.TrimRight(r.source[:in.end-len("/>")], " \t")
		return change{span{len(tag), in.end}, ">\n" + indented(block, margin+r.unit(), r.unit()) + "\n" + margin + "</" + element(in.key) + ">"}, nil
	case in.from < 0 && in == r.root:
		return change{}, apierr.Conflict("This is not JSON, so there is nowhere to put anything. It has to begin with a {.")
	case in.from < 0 || r.f.Syntax == "json" && list != (r.source[in.from-1] == '['):
		return change{}, apierr.Conflict("There is no room under %s for this, because of what it is set to. Take that out first.", in.key)
	}
	return r.beside(in, what, key, block), nil
}

// wrap makes a step of a path, with a block in it.
func (f *Format) wrap(step, block string) string {
	name := element(step)
	block = "\n" + indented(block, "  ", "  ")
	switch f.Syntax {
	case "yaml":
		return name + ":" + block
	case "json":
		if name, list := strings.CutSuffix(step, "[]"); list {
			return `"` + name + `": [` + block + "\n]"
		}
		return `"` + name + `": {` + block + "\n}"
	}
	tag := opening(step)
	if more := f.Elements[name]; more != "" {
		tag += " " + more
	}
	return "<" + tag + ">" + block + "\n</" + name + ">"
}

// beside puts a block among what something holds, next to what is listed next to its
// directive. What is in a condition is gone round, because the condition is not the block's.
func (r *reading) beside(in *node, what saying, key, block string) change {
	next, after := r.neighbour(in, what.directive, key)
	if !r.f.lines() && (in != r.root || r.f.Syntax == "json") {
		block = indented(block, r.inner(in), r.unit())
	}
	if r.f.Syntax == "json" {
		return r.member(in, next, after, block)
	}

	// The parts of a preseed and of a kickstart are kept apart by an empty line.
	apart := false
	if r.f.lines() {
		if at, any := r.home(what, key, next); any {
			return r.lay(at, block, in, r.remarks[r.line(at)] && !r.headed(r.line(at)))
		}
		says, known := r.says[next]
		apart = !known || sections[key] || r.f.directives[says.directive].Section != r.f.directives[what.directive].Section
		if known {
			run := r.run(next)
			if next = run[0]; after {
				next = run[len(run)-1]
			}
		}
	}

	at := in.from
	switch {
	case next == nil && in == r.root:
		at = len(r.source)
	case next == nil:
		at = r.remark(at)
	case after:
		at = r.remark(r.outside(next.end, in, true))
	default:
		at = r.above(r.outside(next.start, in, false), r.f.lines() && !apart)
	}

	return r.lay(at, block, in, apart)
}

// lay puts a block at a place, with an empty line on either side of it if it is to be apart, and where
// one line would take the next with it.
func (r *reading) lay(at int, block string, in *node, apart bool) change {
	over, end := r.line(at), at
	if at == 0 || r.source[at-1] == '\n' {
		over, end = over-1, max(at-1, 0)
	}
	if !r.blank(over) && (apart || r.joins(end)) {
		block = "\n" + block
	}
	if !r.blank(over+1) && (apart || scan(block).joins(len(block))) {
		block += "\n"
	}
	return r.fit(at, block, in)
}

// home is the end of what a preseed or a kickstart has under the heading that is about a directive.
// What would be next to that otherwise may well be under another one.
func (r *reading) home(what saying, key string, next *node) (at int, any bool) {
	section := r.f.directives[what.directive].Section
	i := slices.IndexFunc(r.heads, func(h heading) bool { return r.f.about(h.title) == section })
	if i < 0 {
		return 0, false
	}
	first, to := r.heads[i].line+r.heads[i].lines-1, len(r.source)
	from := r.starts[first-1]
	if i+1 < len(r.heads) {
		to = r.starts[r.heads[i+1].line-1]
	}
	if says, known := r.says[next]; known && next.start >= from && next.start < to && r.f.directives[says.directive].Section == section {
		return 0, false
	}

	at = from + len(strings.TrimRight(r.on(first), " \t\r"))
	for _, c := range r.comments {
		if c.start >= from && c.start < to {
			at = max(at, c.end)
		}
	}
	for _, n := range r.root.kids {
		switch {
		case n.start >= from && n.start < to:
			at = max(at, r.remark(r.outside(n.end, r.root, true)))
		case n.start < from && sections[n.key] && !sections[key], n.start >= to && !sections[n.key] && sections[key]:
			return 0, false // The commands of a kickstart come before its sections.
		}
	}
	return at, true
}

// neighbour is what a directive goes next to, and whether after it: after the nearest that is
// listed before it, or else before the nearest that is listed after it. One of its own part
// comes before all others.
func (r *reading) neighbour(in *node, directive int, key string) (next *node, after bool) {
	kids := in.kids
	if len(kids) > 0 {
		next, after = kids[len(kids)-1], true
	}
	// A kickstart has its commands first, and its sections after them.
	switch first := slices.IndexFunc(kids, func(n *node) bool { return sections[n.key] }); {
	case first < 0 && sections[key]:
		kids = nil
	case first >= 0 && sections[key]:
		kids = kids[first:]
	case first >= 0:
		next, after, kids = kids[first], false, kids[:first]
	}

	ranks, total, best := r.ranks(), len(r.f.directives), -1
	pass := slices.Index(r.f.Order, key)
	for _, n := range kids {
		rank, known := ranks[n]
		mine := directive
		if pass >= 0 {
			rank, mine = slices.Index(r.f.Order, n.key), pass
			known = rank >= 0
		}
		if !known {
			continue
		}
		score := total - rank
		if rank <= mine {
			score = total + rank
		}
		if pass < 0 && r.f.directives[rank].Section == r.f.directives[mine].Section {
			score += 2 * total
		}
		if score > best || score == best && rank <= mine {
			next, after, best = n, rank <= mine, score
		}
	}
	return next, after
}

// ranks is where in the list things are: by their directive, or by the first of those that
// they hold. What a directive says in other places as well has no say in where those are.
func (r *reading) ranks() map[*node]int {
	ranks := map[*node]int{}
	for n, says := range r.says {
		for ; n != nil; n = n.up {
			if rank, known := ranks[n]; !known || says.directive < rank {
				ranks[n] = says.directive
			}
			if says.place > 0 {
				break
			}
		}
	}
	return ranks
}

// member puts a block into an object or a list of JSON, with a comma between it and others.
func (r *reading) member(in, next *node, after bool, block string) change {
	i := slices.Index(in.kids, next) // of what comes after it
	if after {
		i++
	}
	if i >= 0 && i < len(in.kids) {
		block += ","
	}
	if i <= 0 {
		return r.fit(in.from, block, in)
	}
	at := r.outside(in.kids[i-1].end, in, true)
	rest := strings.TrimLeft(r.plain[at:], " \t\n")
	if strings.HasPrefix(rest, ",") {
		return r.fit(len(r.plain)-len(rest)+1, block, in)
	}
	c := r.fit(at, block, in)
	c.with = "," + c.with
	return c
}

// fit puts whole lines before the line that begins at a place, or after the one that it is on.
// What else is on that goes on a line of its own.
func (r *reading) fit(at int, block string, in *node) change {
	if at == 0 || r.source[at-1] == '\n' {
		return change{span{at, at}, block + "\n"}
	}
	rest := len(r.source) - len(strings.TrimLeft(r.source[at:], " \t"))
	if rest == len(r.source) || r.source[rest] == '\n' {
		return change{span{rest, rest}, "\n" + block}
	}
	margin, _ := r.margin(in.start)
	return change{span{at, rest}, "\n" + block + "\n" + margin}
}

// outside goes from a place out of every block that is in something, forward or back.
func (r *reading) outside(at int, in *node, forward bool) int {
	for b := r.around(at); b != nil && b.start >= in.from; b = b.outer {
		if at = b.start; forward {
			at = b.end
		}
	}
	return at
}

// remark goes past a comment on the rest of a line, which is about what is on the line.
func (t *text) remark(at int) int {
	rest := len(t.source) - len(strings.TrimLeft(t.source[at:], " \t"))
	for _, c := range t.comments {
		if c.start == rest {
			return c.end
		}
	}
	return at
}

// above goes to the beginning of a line, and over the comments right above it, which are
// about it. One that begins with ## is the heading of a part, which what belongs to the part
// stays under.
func (t *text) above(at int, under bool) int {
	for _, c := range slices.Backward(t.comments) {
		if c.start >= at {
			continue
		}
		_, alone := t.margin(c.start)
		if !alone || t.line(c.end)+1 != t.line(at) || under && strings.HasPrefix(t.source[c.start:], "##") {
			break
		}
		at = c.start
	}
	if _, alone := t.margin(at); alone {
		return t.starts[t.line(at)-1]
	}
	return at
}

// inner is how far in the lines are that something holds.
func (r *reading) inner(in *node) string {
	for _, n := range in.kids {
		if margin, alone := r.margin(n.start); alone {
			return margin
		}
	}
	margin, _ := r.margin(in.start)
	return margin + r.unit()
}

// unit is how much further in each step is, by the first that the file has.
func (t *text) unit() string {
	for _, n := range t.all {
		out, _ := t.margin(n.up.start)
		if in, alone := t.margin(n.start); alone && len(in) > len(out) && strings.HasPrefix(in, out) {
			return in[len(out):]
		}
	}
	return "  "
}

var cdata = regexp.MustCompile(`(?s)<!\[CDATA\[.*?\]\]>`)

// indented is a block that is written with two blanks for each step, as a file has it. What is
// nothing but tags stays at the left, and so does the text that a filter makes one line of and
// that of a script in XML.
func indented(block, margin, unit string) string {
	plain := cdata.ReplaceAllStringFunc(scan(block).plain, func(text string) string {
		return strings.ReplaceAll(text, "\n", " ")
	})
	var out strings.Builder
	at := 0
	for line := range strings.SplitSeq(plain, "\n") {
		source := block[at : at+len(line)]
		if at > 0 {
			out.WriteByte('\n')
		}
		at += len(line) + 1
		if strings.TrimSpace(line) != "" {
			body := strings.TrimLeft(source, " ")
			in := len(source) - len(body)
			out.WriteString(margin + strings.Repeat(unit, in/2) + strings.Repeat(" ", in%2))
			source = body
		}
		out.WriteString(source)
	}
	return out.String()
}
