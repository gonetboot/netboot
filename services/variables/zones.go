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
	_ "embed"
	"strings"
)

// renamed is the time zones that once had another name: that one, and what each is called now. It
// is what Debian has in its package tzdata-legacy. No install brings that along, and what an
// installer makes of an old name is UTC, without a word. They are still about: a preseed of some
// years ago says US/Eastern, and Chrome knows India only as Asia/Calcutta.
//
//go:embed zones.txt
var renamed string

var present = func() map[string]string {
	zones := map[string]string{}
	for line := range strings.Lines(renamed) {
		old, now, _ := strings.Cut(strings.TrimSpace(line), " ")
		zones[old] = now
	}
	return zones
}()

// Zone is the name that a time zone has now.
func Zone(name string) string {
	if now, old := present[name]; old {
		return now
	}
	return name
}
