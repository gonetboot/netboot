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

package library_test

import (
	"regexp"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/entries"
	"github.com/gonetboot/netboot/services/library"
	"github.com/gonetboot/netboot/testsupport/check"
)

func load(t *testing.T) *library.Library {
	t.Helper()
	t.Parallel()
	return check.Must[*library.Library](t)(library.Load())
}

func TestEverySystemHasAFileToStartFrom(t *testing.T) {
	var got []string
	for _, f := range load(t).Starters {
		got = append(got, string(f.Format)+" "+f.Name)
	}
	check.Equal(t, "the starters, as they are offered", got, []string{
		"preseed debian-preseed",
		"cloud-init ubuntu-autoinstall",
		"kickstart rhel-kickstart",
		"other opensuse-agama",
		"other alpine-install",
		"other arch-install",
		"unattend windows-unattend",
	})
}

func TestEveryFileSaysWhatItIsFor(t *testing.T) {
	files := load(t)
	for _, f := range files.Starters {
		check.True(t, f.Name+" has a picture", slices.Contains(entries.Icons, f.System))
	}
	name := regexp.MustCompile(`^[a-z0-9][a-z0-9._-]*$`)
	seen := map[string]bool{}
	for _, f := range slices.Concat(files.Starters, files.Snippets) {
		check.True(t, f.Name+" is a name one can type, and the only one", name.MatchString(f.Name) && !seen[f.Name])
		check.True(t, f.Name+" is described in sentences", strings.HasSuffix(f.Comment, ".") && !strings.ContainsAny(f.Comment, "'\n"))
		check.True(t, f.Name+" ends with a whole line", strings.HasSuffix(f.Text, "\n"))
		seen[f.Name] = true
	}
}

// An include of a snippet that is not there would only be found by a machine that asks for
// its file.
func TestAStarterIncludesOnlySnippetsThatAreThere(t *testing.T) {
	files := load(t)
	formats := map[string]models.Format{}
	for _, s := range files.Snippets {
		formats[s.Name] = s.Format
	}
	include := regexp.MustCompile(`\{%\s*include\s+"([^"]*)"`)
	included := map[string]bool{}
	for _, f := range slices.Concat(files.Starters, files.Snippets) {
		for _, found := range include.FindAllStringSubmatch(f.Text, -1) {
			format := formats[found[1]]
			check.True(t, f.Name+" can include "+found[1], format == models.FormatAny || format == f.Format)
			included[found[1]] = true
		}
	}
	included[library.WindowsInstall] = true
	check.Equal(t, "snippets that something uses", len(included), len(files.Snippets))
}

func TestAListThatIsWrongIsRefused(t *testing.T) {
	t.Parallel()
	for list, word := range map[string]string{
		"templates: [{ name: a, file: a.j2 }]": "the file of a",
		"snippets: [{ name: b, file: b.j2 }]":  "the file of b",
		"templates: [{ name: a, flie: a.j2 }]": "flie",
		"templates: [{ name: a, file: a.j2 }":  "library.yaml",
	} {
		_, err := library.Read(fstest.MapFS{"library.yaml": {Data: []byte(list)}})
		check.Fails(t, err, word)
	}
	_, err := library.Read(fstest.MapFS{})
	check.Fails(t, err, "library.yaml")
}
