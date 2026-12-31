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
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gonetboot/netboot/testsupport"
	"github.com/gonetboot/netboot/testsupport/check"
)

// github stands in for gh, and knows the releases that are out.
const github = `#!/bin/sh
case " $RELEASED " in
  *" $3 "*) ;;
  *HTTP*) echo "$RELEASED" >&2; exit 1 ;;
  *) echo "release not found" >&2; exit 1 ;;
esac
`

// A merge into master that has a new version is a release, which nobody can take back. So what a
// script says of it is tried here, each time in a repository of its own.
func TestWhatIsReleased(t *testing.T) {
	t.Parallel()
	for name, one := range map[string]struct {
		version     string
		before, now string // the tags that older commits have, and those of the newest
		released    string // of all these
		undescribed bool   // by the changelog

		answer, says string
		fails        bool
	}{
		"the first version": {version: "1.0.0", answer: "tag=v1.0.0\nnew=true\n"},
		"a higher one":      {version: "1.10.1", before: "v1.9.0 v1.10.0", released: "v1.9.0 v1.10.0", answer: "tag=v1.10.1\nnew=true\n"},
		"a pre-release":     {version: "2.0.0-rc.1", before: "v1.10.0", released: "v1.10.0", answer: "tag=v2.0.0-rc.1\nnew=true\n"},
		"what comes after its pre-release": {
			version: "2.0.0", before: "v1.10.0 v2.0.0-rc.1", released: "v1.10.0 v2.0.0-rc.1", answer: "tag=v2.0.0\nnew=true\n",
		},

		"one that is out":         {version: "1.10.0", before: "v1.10.0", released: "v1.10.0", says: "::notice::v1.10.0 is out already"},
		"one that came out of it": {version: "1.10.0", now: "v1.10.0", released: "v1.10.0", says: "::notice::v1.10.0 is out already"},
		"one whose run broke off": {
			version: "1.10.0", now: "v1.10.0", answer: "tag=v1.10.0\n", says: "::notice::v1.10.0 has no release yet, so this goes on",
		},
		"one whose run broke off at an older commit": {version: "1.10.0", before: "v1.10.0", says: "::warning::v1.10.0 has no release"},

		"one that GitHub does not answer for": {
			version: "1.10.0", now: "v1.10.0", released: "HTTP 503", says: "::error::GitHub does not say whether v1.10.0 has a release: HTTP 503", fails: true,
		},
		"a lower one": {
			version: "1.9.1", before: "v1.9.0 v1.10.0", released: "v1.9.0 v1.10.0", says: "::error::VERSION is 1.9.1, and 1.10.0 is out", fails: true,
		},
		"a pre-release of one that is out": {
			version: "1.10.0-rc.2", before: "v1.10.0", released: "v1.10.0", says: "::error::VERSION is 1.10.0-rc.2, and 1.10.0 is out", fails: true,
		},
		"one that is no version":               {version: "1.10", says: "::error::VERSION '1.10' is not semver", fails: true},
		"one that the changelog does not have": {version: "1.0.0", undescribed: true, says: "CHANGELOG.md has no '## 1.0.0 / YYYY-MM-DD'", fails: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			repo, programs := t.TempDir(), t.TempDir()
			run := func(name string, args ...string) (answer, says string, err error) {
				cmd := exec.CommandContext(t.Context(), name, args...)
				var out, errors strings.Builder
				cmd.Dir, cmd.Stdout, cmd.Stderr = repo, &out, &errors
				cmd.Env = append(os.Environ(), "PATH="+programs+string(os.PathListSeparator)+os.Getenv("PATH"), "RELEASED="+one.released,
					"GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_SYSTEM="+os.DevNull, "GIT_AUTHOR_NAME=Alice", "GIT_COMMITTER_NAME=Alice",
					"GIT_AUTHOR_EMAIL=alice@example.net", "GIT_COMMITTER_EMAIL=alice@example.net")
				err = cmd.Run()
				return out.String(), errors.String(), err
			}
			git := func(args ...string) {
				t.Helper()
				_, says, err := run("git", args...)
				check.True(t, says, err == nil)
			}

			changelog := "## " + one.version + " / 2000-01-04\n"
			if one.undescribed {
				changelog = "## main / unreleased\n"
			}
			for file, content := range map[string]string{"VERSION": one.version + "\n", "CHANGELOG.md": changelog, "Makefile": document(t, "Makefile")} {
				check.OK(t, os.WriteFile(filepath.Join(repo, file), []byte(content), 0o600))
			}
			check.OK(t, os.Mkdir(filepath.Join(repo, "scripts"), 0o750))
			testsupport.Program(t, filepath.Join(repo, "scripts", "new-version.sh"), document(t, "scripts/new-version.sh"))
			testsupport.Program(t, filepath.Join(programs, "gh"), github)
			git("init", "--quiet")
			for _, tags := range []string{one.before, one.now} {
				git("commit", "--quiet", "--allow-empty", "--message", "Merge")
				for tag := range strings.FieldsSeq(tags) {
					git("tag", tag)
				}
			}

			answer, says, err := run("scripts/new-version.sh")
			check.Equal(t, "the answer", answer, one.answer)
			check.Contains(t, says, one.says)
			check.Equal(t, "it fails", err != nil, one.fails)
		})
	}
}
