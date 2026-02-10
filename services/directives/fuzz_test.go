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
	_, files := load(f)
	for _, seed := range seeds {
		add(seed)
	}
	for _, s := range files.Starters {
		add(s.Text)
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
			for id, lines := range found.Lines {
				if !slices.IsSorted(lines) || lines[0] < 1 || lines[len(lines)-1] > last {
					t.Errorf("%s of a %s is on lines %v of %d", id, format.ID, lines, last)
				}
			}
			for _, p := range found.Problems {
				if p.Title == "" || p.More == "" || p.Line < 0 || p.Line > last {
					t.Errorf("a %s of %d lines has %+v", format.ID, last, p)
				}
			}
		}
	})
}
