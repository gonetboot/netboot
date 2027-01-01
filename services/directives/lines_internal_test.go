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
	"testing"

	"github.com/gonetboot/netboot/testsupport/check"
)

// What a directive says is taken apart to put each line where the file has one of its name, and
// is the same again when all of them end up in one place.
func TestLinesAreTakenApartAndPutTogether(t *testing.T) {
	t.Parallel()
	const block = "a b{% if c %} d{% endif %}\n\na e\n# Why\n{% if f %}\na g\nh i\n{% endif %}\n"
	var texts []string
	var names [][]string
	for _, one := range pieces("kickstart", block) {
		texts, names = append(texts, one.text), append(names, one.names)
	}
	check.Equal(t, "what stays together", texts, []string{"a b{% if c %} d{% endif %}", "a e", "# Why\n{% if f %}\na g\nh i\n{% endif %}"})
	check.Equal(t, "its names", names, [][]string{{"a"}, {"a"}, {"a", "h"}})
	check.Equal(t, "one under the other", under(texts)+"\n", block)
}
