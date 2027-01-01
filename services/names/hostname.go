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

package names

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/gonetboot/netboot/models"
)

const (
	// longestLabel is how long a part of a hostname may be, between two dots.
	longestLabel    = 63
	longestHostname = 253
)

var hostnameShape = regexp.MustCompile(`^[a-zA-Z0-9]([a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?(\.[a-zA-Z0-9]([a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?)*$`)

// IsHostname reports whether a machine and whoever it asks both take a text for a hostname, or
// for the domain of some.
func IsHostname(text string) bool {
	return len(text) <= longestHostname && hostnameShape.MatchString(text)
}

// Hostname is what a machine calls itself: what it was told to, and otherwise what its name
// comes to. That can say what a hostname cannot, and for one that says nothing else there is
// its number.
func Hostname(m *models.Machine) string {
	if m.Hostname != "" {
		return m.Hostname
	}
	var labels []string
	for label := range strings.SplitSeq(strings.ReplaceAll(Slug(m.Name), "_", "-"), ".") {
		label = strings.Trim(label, "-")
		if label = strings.TrimRight(label[:min(len(label), longestLabel)], "-"); label != "" {
			labels = append(labels, label)
		}
	}
	if labels == nil {
		return fmt.Sprintf("machine-%d", m.ID)
	}
	return strings.Join(labels, ".")
}
