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
)

// secretWords are in the names of what is not for everybody to read.
var secretWords = []string{"password", "passwd", "passphrase", "secret", "token", "credential", "psk"}

// Secret reports whether a variable is only for whoever may change it to read. That goes by
// its name, because anybody can make up a variable, and nothing else says what one is for.
func Secret(name string) bool {
	name = strings.ToLower(name)
	return name == "key" || strings.HasSuffix(name, "_key") ||
		slices.ContainsFunc(secretWords, func(word string) bool { return strings.Contains(name, word) })
}

// Shown is variables as somebody may read them. Without secrets, those are left out, and
// hidden is what they are called: whoever looks should not think that there are none.
func Shown(all map[string]string, secrets bool) (shown map[string]string, hidden []string) {
	shown, hidden = make(map[string]string, len(all)), []string{}
	for name, value := range all {
		if Secret(name) && !secrets {
			hidden = append(hidden, name)
			continue
		}
		shown[name] = value
	}
	slices.Sort(hidden)
	return shown, hidden
}
