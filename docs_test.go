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

package main

import (
	"os"
	"path"
	"regexp"
	"strings"
	"testing"

	"github.com/gonetboot/netboot/testsupport/check"
)

var (
	links    = regexp.MustCompile(`\]\(([^)\s]+)\)|(?:src|srcset|href)="([^"]+)"|(?m:^\[\w+\]: (\S+)$)`)
	headings = regexp.MustCompile(`(?m)^#+ (.+)$`)
	code     = regexp.MustCompile("(?ms)^```.*?^```$")
	notInIDs = regexp.MustCompile(`[^\w\- ]`)
	ours     = regexp.MustCompile(`^https://(?:github\.com/gonetboot/netboot/blob|raw\.githubusercontent\.com/gonetboot/netboot)/develop/`)
)

// The README is the page of the image on Docker Hub as well. That ends after 25,000 bytes, and a link
// from it to a file of the repository leads nowhere unless it has the whole address.
func TestTheReadmeWorksOnDockerHub(t *testing.T) {
	text := document(t, "README.md")
	check.True(t, "it has no more than 25,000 bytes", len(text) <= 25_000)
	for _, to := range linksOf(text) {
		check.True(t, to+" is a whole address, or on the page", strings.HasPrefix(to, "https://") || to[0] == '#')
	}
}

// What the documents link to in this repository is there, down to the heading.
func TestLinksInTheDocuments(t *testing.T) {
	for _, name := range []string{"README.md", "CONTRIBUTING.md", ".deploy/README.md", "docs/api.md", "docs/inventory.md"} {
		for _, to := range linksOf(document(t, name)) {
			file, heading, _ := strings.Cut(to, "#")
			switch {
			case file == "https://github.com/gonetboot/netboot":
				file = "README.md"
			case ours.MatchString(file):
				file = ours.ReplaceAllString(file, "")
			case strings.Contains(file, "://"):
				continue
			case file == "":
				file = name
			default:
				file = path.Join(path.Dir(name), file)
			}
			_, err := os.Stat(file)
			check.OK(t, err)
			if heading != "" {
				check.True(t, name+" links to "+to+", which is there", idsOf(document(t, file))[heading])
			}
		}
	}
}

// document is the text of one of them.
func document(t *testing.T, name string) string {
	t.Helper()
	return string(check.Must[[]byte](t)(os.ReadFile(name)))
}

// linksOf is where a text leads, but for what is in its examples.
func linksOf(text string) []string {
	var all []string
	for _, m := range links.FindAllStringSubmatch(code.ReplaceAllString(text, ""), -1) {
		all = append(all, m[1]+m[2]+m[3])
	}
	return all
}

// idsOf is what GitHub and Docker Hub call the headings of a text in an address.
func idsOf(text string) map[string]bool {
	ids := map[string]bool{}
	for _, m := range headings.FindAllStringSubmatch(code.ReplaceAllString(text, ""), -1) {
		ids[strings.ReplaceAll(notInIDs.ReplaceAllString(strings.ToLower(m[1]), ""), " ", "-")] = true
	}
	return ids
}
