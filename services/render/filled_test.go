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

package render_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/gonetboot/netboot/testsupport/check"
)

// traced fills a template in and says what was: each stretch with the line of its tag, and what it
// is of.
func traced(t *testing.T, snippets map[string]string, body string, values map[string]any) (string, []string) {
	t.Helper()
	r := among(snippets)
	file := check.Must[string](t)(r.Render(t.Context(), body, values))
	var all []string
	for _, f := range r.Trace(t.Context(), body, values, file) {
		of := strings.Join(f.Names, " ")
		if f.Snippet != "" {
			of = "snippet " + f.Snippet
		}
		all = append(all, fmt.Sprintf("%d: %s = %s", f.Line, of, file[f.From:f.To]))
	}
	return file, all
}

func TestWhatWasFilledInIsKnown(t *testing.T) {
	values := map[string]any{
		"timezone": "Europe/Berlin", "arch": "aarch64", "packages": "htop vim", "empty": "", "é": 1,
		"primary": map[string]any{"ip_address": "10.20.0.11", "ipv4": map[string]any{"cidr": "10.20.0.11/24"}},
	}
	snippets := map[string]string{
		"disk": "# Which\nDISK=/dev/sda\n  echo {{ timezone }} \\\n    >> x\n", "one": "a", "nothing": "", "outer": "{% include \"one\" %}b\n",
	}
	for _, c := range []struct {
		what, body, file string
		filled           []string
	}{
		{"a value", "é {{ timezone }}\n", "é Europe/Berlin\n", []string{"1: timezone = Europe/Berlin"}},
		{"one that nobody has set", "a\n{{ locale | default(\"C\") }}", "a\nC", []string{"2: locale = C"}},
		{"one that is empty", "{{ empty }}{{ nobody }}-", "-", nil},
		{"a part of one", "{{ primary.ip_address }} {{ primary.ipv4.cidr }}", "10.20.0.11 10.20.0.11/24", []string{"1: primary.ip_address = 10.20.0.11", "1: primary.ipv4.cidr = 10.20.0.11/24"}},
		{"a choice", `{{ "arm64" if arch == "aarch64" and not nobody is defined else 'amd64' }}`, "arm64", []string{"1: arch nobody = arm64"}},
		{"what a method makes", `{{ timezone.split("/")[1] | replace("e", "é") if timezone else "UTC" }}`, "Bérlin", []string{"1: timezone = Bérlin"}},
		{"of a loop", "{% for p in packages.split(\" \") %}\n- {{ p }}\n{% endfor %}\n", "- htop\n- vim\n", []string{"2: packages = htop", "2: packages = vim"}},
		{"set in the file", "{% set a = timezone %}{% set b = a ~ arch %}{% set c = c %}\n{{ b }}", "Europe/Berlinaarch64", []string{"2: arch timezone = Europe/Berlinaarch64"}},
		{"made of nothing else", "{{ range(2) | length }}{% for a in [1] %}{{ loop.index }}{% endfor %}", "21", []string{"1:  = 2", "1:  = 1"}},
		{"a snippet", "a\n  {% include \"disk\" %}\nb\n", "a\n# Which\nDISK=/dev/sda\n  echo Europe/Berlin \\\n    >> x\nb\n", []string{"2: snippet disk = # Which\nDISK=/dev/sda\n  echo Europe/Berlin \\\n    >> x\n"}},
		{"a snippet in a snippet", "{% include \"outer\" %}{% include \"nothing\" %}", "ab\n", []string{"1: snippet outer = ab\n"}},
		{"on one line", "x '{% filter oneline %}\n{% include \"disk\" %}\n{% include \"nothing\" %}\ny {{ arch }}\n{% include \"one\" %}\n{% endfilter %}'\n",
			"x 'DISK=/dev/sda ; echo Europe/Berlin >> x ; y aarch64 ; a'\n",
			[]string{"2: snippet disk = DISK=/dev/sda ; echo Europe/Berlin >> x", "4: arch = aarch64", "5: snippet one = a"}},
		{"kept as it is", "{% raw %}{{ a }}{% endraw %}{{ arch }}", "{{ a }}aarch64", []string{"1: arch = aarch64"}},
		{"put aside first", "{% set a %}{{ arch }}{% endset %}{% filter upper %}{{ arch }}{% endfilter %}{% if arch %}{{ a }}{% endif %}", "AARCH64aarch64", []string{"1: a = aarch64"}},
		{"with blanks taken away", "a {{- arch }} {%- if arch %} {{ arch }}{% endif %}", "aaarch64 aarch64", []string{"1: arch = aarch64"}},
		{"with blanks that are to stay", " {%+ include \"one\" +%}\n {% include \"one\" %}\nb", " a\nab", []string{"1: snippet one = a", "2: snippet one = a"}},
	} {
		file, filled := traced(t, snippets, c.body, values)
		check.Equal(t, "the file, of "+c.what, file, c.file)
		check.Equal(t, c.what, filled, c.filled)
	}
}

// A guess would send somebody to the wrong place.
func TestWhatCannotBeKnownIsNotSaid(t *testing.T) {
	values := map[string]any{"arch": "aarch64", "marked": "\U000F0000"}
	for what, body := range map[string]string{
		"a length that the marks change": "{% filter oneline %}{{ arch }}\n{% endfilter %}{% set a %}b{% endset %}{% filter length %}{{ arch }}{% endfilter %}{{ marked }}",
		"what looks like a mark":         "{{ marked }}",
	} {
		_, filled := traced(t, nil, body, values)
		check.Equal(t, what, filled, []string(nil))
	}
	r := among(nil)
	check.Equal(t, "of another file", len(r.Trace(t.Context(), "{{ arch }}", values, "x86_64")), 0)
	check.Equal(t, "of a template with a mistake", len(r.Trace(t.Context(), "{{ arch }", values, "")), 0)
	check.Equal(t, "of more tags than there are marks", len(r.Trace(t.Context(), strings.Repeat("{{ a }}", 1<<16), values, "")), 0)
}
