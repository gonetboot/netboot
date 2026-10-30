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

package directives_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/gonetboot/netboot/services/directives"
)

// seeds are texts that tags, quotes and ends are missing from, or are where nobody would
// have them.
var seeds = []string{
	"", "\n", "\r\n", "{", "{%", "{{", "{{}}", "{%%}", "{##}", "{% if %}", "{% endif %}", "{% raw %}{{", "{%- if a -%}\n\n{%+ endif +%}",
	"{% if a %}{% else %}{% for b in c %}{% endif %}{% endfor %}", "%end", "%packages\n%pre\n", "lang C \\\n", "\\\n{% if a %}\n\\",
	"a:\n - b\n- c:\n   d", "- - - a", strings.Repeat("- ", 99), "autoinstall:\n\tversion: 1", "autoinstall: |\nversion: 1", "'a': \"b", "? a\n: b", "a: {b: [c",
	"<", "<a", "<a/", "<a/>", "</a>", "<a></b></a>", "<!--", "<![CDATA[", "<?", "<a b='c", "<unattend/>", "<unattend><settings pass=\"\"/>",
	"[", "{}", "{,}", "{\"a\"", "{\"a\":", "{\"a\": \"", "{\"storage\": {\"files\": [}", "{\"storage\": [{\"files\": 1}]}", "{%%}{", "\x00\x01\xff",
}

func addSeeds(f *testing.F, add func(text string)) {
	f.Helper()
	all, files := load(f)
	for _, seed := range seeds {
		add(seed)
	}
	for _, s := range files.Starters {
		add(s.Text)
	}
	for _, format := range all.Formats {
		text, err := format.Start(nil)
		if err != nil {
			f.Fatal(err)
		}
		add(text)
	}
}

func FuzzReading(f *testing.F) {
	all, _ := load(f)
	addSeeds(f, func(text string) { f.Add(text) })
	f.Fuzz(func(t *testing.T, text string) {
		for _, format := range all.Formats {
			found, err := format.Read(text)
			if err != nil {
				t.Skip(err)
			}
			last := strings.Count(text, "\n") + 1
			for id, lines := range linesIn(found) {
				if !slices.IsSorted(lines) || lines[0] < 1 || lines[len(lines)-1] > last {
					t.Errorf("%s of a %s is on lines %v of %d", id, format.ID, lines, last)
				}
			}
			for _, p := range found.Problems {
				if p.Title == "" || p.More == "" || p.Line < 0 || p.Line > last {
					t.Errorf("a %s of %d lines has %+v", format.ID, last, p)
				}
			}
			next := 1
			for _, p := range found.Parts {
				if p.From != next || p.To < p.From || p.Title == "" || p.Heading > p.To-p.From+1 {
					t.Errorf("a %s has a part %+v, and line %d comes next:\n%q", format.ID, p, next, text)
				}
				next = p.To + 1
			}
			for _, some := range [][]directives.Lines{found.Notes, found.ByHand} {
				for _, l := range some {
					if l.From < 1 || l.To < l.From || l.To > last {
						t.Errorf("a %s of %d lines has %+v:\n%q", format.ID, last, l, text)
					}
				}
			}
		}
	})
}

// A setting that is answered as it was says the same as before, and one that is taken out is gone.
func FuzzChanging(f *testing.F) {
	all, _ := load(f)
	addSeeds(f, func(text string) {
		for i := range all.Formats {
			f.Add(text, uint8(i), uint8(len(text)))
		}
	})
	f.Fuzz(func(t *testing.T, text string, kind, which uint8) {
		format := all.Formats[int(kind)%len(all.Formats)]
		found, err := format.Read(text)
		if err != nil || len(found.Settings) == 0 {
			t.Skip(err)
		}
		s := found.Settings[int(which)%len(found.Settings)]
		if s.Values != nil {
			if edit, err := format.Change(text, s.ID, s.Lines[0].From, nil); err != nil || edit.Apply(text) != text {
				t.Errorf("%s of a %s, with nothing changed: %v\n%q\n%q", s.ID, format.ID, err, text, edit.Apply(text))
			}
		}
		edit, err := format.TakeOut(text, s.ID, s.Lines[0].From)
		if err != nil {
			t.Skip(err)
		}
		if after, err := format.Read(edit.Apply(text)); err == nil && !found.Unreadable && len(after.Settings) >= len(found.Settings) {
			t.Errorf("%s of a %s was taken out, and is there:\n%q\n%q", s.ID, format.ID, text, edit.Apply(text))
		}
	})
}

// What is put into a text is all that changes in it: everything else that the text says, it
// still says as often.
func FuzzPlacing(f *testing.F) {
	all, _ := load(f)
	addSeeds(f, func(text string) {
		for i := range all.Formats {
			f.Add(text, uint8(i), uint8(len(text)), "")
		}
	})
	f.Fuzz(func(t *testing.T, text string, kind, which uint8, value string) {
		format := all.Formats[int(kind)%len(all.Formats)]
		list := directivesOf(format)
		d := list[int(which)%len(list)]
		values := map[string]string{}
		if len(d.Fields) > 0 && value != "" {
			values[d.Fields[0].Name] = value
		}
		edit, err := format.Place(text, d.ID, values)
		if err != nil {
			t.Skip(err)
		}
		after := edit.Apply(text)
		found, err := format.Read(after)
		if err != nil {
			t.Skip(err)
		}
		is := linesIn(found)
		if !known(found, d.ID, edit.Found) {
			t.Errorf("%s of a %s is on lines %v, and not on %d:\n%q\n%q", d.ID, format.ID, is[d.ID], edit.Found, text, after)
		}
		before, _ := format.Read(text)
		if len(before.Problems) > 0 && before.Problems[0].Stops {
			return // Where anything is in such a text is anybody's guess.
		}
		was := linesIn(before)
		for _, other := range list {
			same := other.ID == d.ID || other.InsteadOf == d.ID || d.InsteadOf == other.ID
			if len(was[other.ID]) != len(is[other.ID]) && !same {
				t.Errorf("%s in a %s has %s there %d times, and not %d:\n%q\n%q", d.ID, format.ID, other.ID, len(is[other.ID]), len(was[other.ID]), text, after)
			}
		}
	})
}
