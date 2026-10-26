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
	"unicode/utf8"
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
//
// What is marked in it still is afterwards: see Trace.
func oneline(script string) string {
	var out strings.Builder
	last, begun := "", false
	joined := true // the last line goes on in the next one, or there is none
	for line := range strings.Lines(script) {
		before, line, after := apart(line)
		plain := marks.ReplaceAllString(line, "")
		if plain == "" || plain[0] == '#' { // Behind a remark all the rest would be one.
			out.WriteString(before + strings.Join(marks.FindAllString(line, -1), "") + after)
			continue
		}
		for strings.HasPrefix(before, string(ends)) { // of what is on the lines before this one
			out.WriteRune(ends)
			before = before[len(string(ends)):]
		}
		if begun {
			if !joined && !goesOn(last, plain) {
				out.WriteString(" ;")
			}
			out.WriteByte(' ')
		}
		_, joined = strings.CutSuffix(plain, `\`)
		last = strings.TrimSpace(strings.TrimSuffix(plain, `\`))
		begun = begun || last != ""
		out.WriteString(before + strings.TrimSpace(strings.TrimSuffix(line, `\`)) + after)
	}
	return out.String()
}

// apart is a line without the blanks at both ends, and with the marks there by themselves.
func apart(line string) (before, rest, after string) {
	for rest = strings.TrimSpace(line); ; rest = strings.TrimSpace(rest) {
		first, size := utf8.DecodeRuneInString(rest)
		if !isMark(first) {
			break
		}
		before, rest = before+rest[:size], rest[size:]
	}
	for ; ; rest = strings.TrimSpace(rest) {
		last, size := utf8.DecodeLastRuneInString(rest)
		if !isMark(last) {
			return before, rest, after
		}
		after, rest = rest[len(rest)-size:]+after, rest[:len(rest)-size]
	}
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
