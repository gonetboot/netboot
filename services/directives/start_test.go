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
	"testing"

	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/directives"
	"github.com/gonetboot/netboot/testsupport/check"
)

func TestANewFileIsMadeFromAFewChoices(t *testing.T) {
	f := format(t, "preseed")
	plain := check.Must[string](t)(f.Start(nil))
	check.Contains(t, plain, "filesystem{ xfs }")
	check.Lacks(t, plain, "/boot }")
	check.Lacks(t, plain, "linux-swap")

	chosen := check.Must[string](t)(f.Start(map[string]string{"filesystem": "ext4", "swap": "2048", "separate_boot": "true", "boot_size": "700"}))
	check.Contains(t, chosen, "filesystem{ ext4 }")
	check.Contains(t, chosen, "mountpoint{ /boot }")
	check.Contains(t, chosen, "700 700 700")
	check.Contains(t, chosen, "linux-swap")

	each := check.Must[string](t)(f.Start(map[string]string{"filesystem": "per-machine"}))
	check.Contains(t, each, "filesystem{ {{ filesystem }} }")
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
