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

package directives_test

import (
	"regexp"
	"strings"
	"testing"

	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/directives"
	"github.com/gonetboot/netboot/testsupport/check"
)

func TestANewFileIsMadeFromAFewChoices(t *testing.T) {
	f := format(t, "preseed")
	plain := check.Must[string](t)(f.Start(nil))
	check.Contains(t, plain, "filesystem{ xfs }")
	check.Contains(t, plain, "mountpoint{ /boot }")
	check.Lacks(t, plain, "linux-swap")
	const onlyWithLVM = "$defaultignore{ }"
	check.Lacks(t, plain, onlyWithLVM)

	chosen := check.Must[string](t)(f.Start(map[string]string{"filesystem": "ext4", "swap": "2048", "separate_boot": "false"}))
	check.Contains(t, chosen, "filesystem{ ext4 }")
	check.Contains(t, chosen, onlyWithLVM)
	check.Contains(t, chosen, "2048 2048 2048 linux-swap")

	each := check.Must[string](t)(f.Start(map[string]string{"filesystem": "per-machine"}))
	check.Contains(t, each, "filesystem{ {{ filesystem }} }")
}

// told is the variables that a file says at its top that it can be told, and whether it does
// anything with them, be it in one of our snippets.
func told(t *testing.T, text string) map[string]bool {
	t.Helper()
	_, files := load(t)
	for _, snippet := range files.Snippets {
		text = strings.ReplaceAll(text, `{% include "`+snippet.Name+`" %}`, snippet.Text)
	}
	says, remark := map[string]bool{}, regexp.MustCompile(`^#   ([a-z_]+)  +\S`)
	var does strings.Builder
	for line := range strings.SplitSeq(text, "\n") {
		if name := remark.FindStringSubmatch(line); name != nil {
			says[name[1]] = false
		} else if !strings.HasPrefix(line, "#") {
			does.WriteString(line + "\n")
		}
	}
	for name := range says {
		says[name] = regexp.MustCompile(`\{[{%][^\n]*\b` + name + `\b`).MatchString(does.String())
	}
	return says
}

// What is set for a machine goes for it whichever of our files it is installed with.
func TestANewFileCanBeToldWhatTheStarterCan(t *testing.T) {
	t.Parallel()
	for id, all := range map[models.Format][]string{
		models.FormatKickstart: {"repo_url"},
		models.FormatPreseed:   {"mirror_host", "mirror_path", "proxy", "security_host"},
	} {
		all = append(all, "disk", "disk_type", "filesystem", "keymap", "locale", "ntp_server", "packages", "post_kernel_options",
			"root_authorized_keys", "root_password_crypted", "timezone")
		catalogue, _ := load(t)
		f := check.Must[*directives.Format](t)(catalogue.Format(id))
		want := map[string]bool{}
		for _, name := range all {
			want[name] = true
		}
		check.Equal(t, string(id)+", the starter", told(t, starter(t, id)), want)
		delete(want, "filesystem") // which is what somebody chooses for a new one
		check.Equal(t, string(id)+", a new one", told(t, check.Must[string](t)(f.Start(nil))), want)
	}
}

func TestANewFileWithoutChoicesIsOneThatIsKnownToWork(t *testing.T) {
	t.Parallel()
	all, _ := load(t)
	starters := map[models.Format]string{}
	for _, f := range all.Formats {
		if len(f.Choices) == 0 {
			starters[f.ID] = f.Starter
		}
	}
	check.Equal(t, "the starters", starters, map[models.Format]string{
		models.FormatCloudInit: "ubuntu-autoinstall", models.FormatUnattend: "windows-unattend", models.FormatAutoYaST: "", models.FormatIgnition: "",
	})
	f := check.Must[*directives.Format](t)(all.Format("unattend"))
	check.Equal(t, "a file for Windows", check.Must[string](t)(f.Start(nil)), starter(t, "unattend"))

	// The others have none, and are put together.
	f = check.Must[*directives.Format](t)(all.Format("ignition"))
	check.Equal(t, "a file of Ignition", len(read(t, f, check.Must[string](t)(f.Start(nil))).Lines), 6)
}
