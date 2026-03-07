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

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/library"
	"github.com/gonetboot/netboot/services/templates"
	"github.com/gonetboot/netboot/testsupport"
	"github.com/gonetboot/netboot/testsupport/check"
)

func TestASnippetIsFoundByItsName(t *testing.T) {
	t.Parallel()
	gdb := testsupport.OpenDB(t)
	for name, body := range map[string]string{"find-disk": "exactly", "Find Disk": "as a slug", "Disk Layout": "layout", "über": "ueber", "…": "dots"} {
		check.OK(t, gdb.Create(&models.Snippet{Name: name, Format: models.FormatAny, Body: body}).Error)
	}
	service := templates.New(gdb, testsupport.Logger(), &library.Library{})
	faults := testsupport.FaultsIn(t, gdb)
	for name, want := range map[string]string{
		"find-disk": "exactly", "Find Disk": "as a slug", "disk-layout": "layout", "disk layout": "layout", "über": "ueber", "…": "dots",
	} {
		faults.Each(t, func() error {
			got, err := service.Snippet(t.Context(), name)
			if err == nil {
				check.Equal(t, name, got, want)
			}
			return err
		})
	}
	for _, name := range []string{"disk", "", "—"} { // Another one whose name comes to nothing is not this one.
		_, err := service.Snippet(t.Context(), name)
		check.Code(t, err, apierr.CodeNotFound)
		check.Fails(t, err, "There is no snippet “"+name+"”.")
	}
}
