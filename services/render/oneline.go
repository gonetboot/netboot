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

package render

import (
	"regexp"
	"slices"
	"strings"
)

// oneline puts a shell script on one line.
//
// Debian's installer takes all that is run after an install as one value, and a value ends
// with its line. A script could be written with a backslash behind each line, but then no
// other installer could use it. So snippets are written as anybody would write a script, and
// whatever needs one on a single line says so where it includes it:
//
//	d-i preseed/late_command string in-target sh -c '{% filter oneline %}
//	{% include "tune-disks" %}
//	{% endfilter %}'
func oneline(script string) string {
	var out strings.Builder
	last := ""
	joined := true // the last line goes on in the next one, or there is none
	for line := range strings.Lines(script) {
		line = strings.TrimSpace(line)
		if line == "" || line[0] == '#' { // Behind a remark all the rest would be one.
			continue
		}
		if out.Len() > 0 {
			if !joined && !goesOn(last, line) {
				out.WriteString(" ;")
			}
			out.WriteByte(' ')
		}
		last, joined = strings.CutSuffix(line, `\`)
		last = strings.TrimSpace(last)
		out.WriteString(last)
	}
	return out.String()
}

var (
	// unfinished is what a line ends with that has more to come.
	unfinished = []string{"&&", "||", "do", "else", "in", "then"}
	// arm is what a case is compared with. A bracket at the end of a line does not say so by
	// itself: x=$(date) is whole.
	arm = regexp.MustCompile(`^[\w.*?|\[\]-]+\)$`)
)

// goesOn reports whether two lines are one command, so that nothing goes between them.
func goesOn(line, next string) bool {
	words := strings.Fields(line)
	return strings.HasPrefix(next, ";;") || arm.MatchString(line) ||
		strings.ContainsAny(line[len(line)-1:], ";&|({") || slices.Contains(unfinished, words[len(words)-1])
}
