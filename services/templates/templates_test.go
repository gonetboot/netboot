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

package templates_test

import (
	"testing"

	"github.com/gonetboot/netboot/services/library"
	"github.com/gonetboot/netboot/services/templates"
	"github.com/gonetboot/netboot/testsupport"
	"github.com/gonetboot/netboot/testsupport/check"
	"github.com/gonetboot/netboot/testsupport/seed"
)

func TestAnswerFilesAreListedByNameWithoutWhatIsInThem(t *testing.T) {
	t.Parallel()
	gdb := testsupport.OpenDB(t)
	for _, name := range []string{"ubuntu-24", "debian-preseed", "Ubuntu-4"} {
		seed.Template(t, gdb, name)
	}
	service := templates.New(gdb, testsupport.Logger(), &library.Library{})
	testsupport.FaultsIn(t, gdb).Each(t, func() error {
		all, err := service.List(t.Context())
		if err != nil {
			return err
		}
		var names []string
		for _, one := range all {
			names = append(names, one.Name)
			check.Equal(t, "what is in "+one.Name, one.Body, "")
			check.True(t, "it is said when it was changed", !one.UpdatedAt.IsZero())
		}
		check.Equal(t, "all of them", names, []string{"debian-preseed", "Ubuntu-4", "ubuntu-24"})
		return nil
	})
}
