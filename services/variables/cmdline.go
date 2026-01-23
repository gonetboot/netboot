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

package variables

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/gonetboot/netboot/apierr"
)

// longestCmdline is as much of its options as a kernel reads.
const longestCmdline = 2048

// Cmdline is options for a kernel as they are kept, which is one line whatever was pasted.
// They are set in the same places as variables, but add to each other.
func Cmdline(wrong apierr.Fields, field, typed string) string {
	line := strings.Join(strings.Fields(strings.ReplaceAll(typed, "\\\n", " ")), " ")
	switch {
	case utf8.RuneCountInString(line) > longestCmdline:
		wrong.Add(field, "A kernel reads %d characters at most.", longestCmdline)
	case !utf8.ValidString(line) || strings.ContainsFunc(line, unicode.IsControl):
		wrong.Add(field, "This has a character in it that cannot be seen.")
	}
	return line
}

// JoinCmdline puts what the levels say one after another. A kernel mostly goes by the last of
// two that contradict each other, so the nearest to the machine comes last.
func JoinCmdline(lines ...string) string {
	said := slices.DeleteFunc(slices.Clone(lines), func(line string) bool { return line == "" })
	return strings.Join(said, " ")
}
