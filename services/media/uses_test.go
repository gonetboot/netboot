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

package media_test

import (
	"path/filepath"
	"testing"

	"github.com/gonetboot/netboot/db"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/catalogue"
	"github.com/gonetboot/netboot/services/media"
	"github.com/gonetboot/netboot/testsupport"
	"github.com/gonetboot/netboot/testsupport/check"
	"github.com/gonetboot/netboot/testsupport/seed"
)

func TestWhatBootEntriesLoadAndIsNotHereIsKnown(t *testing.T) {
	t.Parallel()
	gdb := testsupport.OpenDB(t)
	known := check.Must[*catalogue.Catalogue](t)(catalogue.Load(filepath.Join(t.TempDir(), "none.yaml")))
	for slug, files := range map[string]int{"here": 2, "coming": 0} {
		check.OK(t, gdb.Create(&models.Media{Name: slug, Slug: slug, Files: files, State: models.MediaReady, StartedAt: db.Now()}).Error)
	}
	seed.Entry(t, gdb, "Here", boots("/media/here/linux"))
	seed.Entry(t, gdb, "On its way", boots("/media/coming/linux"))
	seed.Entry(t, gdb, "web10", boots("/media/debian-13-x86_64/linux"))
	seed.Entry(t, gdb, "web2", func(e *models.BootEntry) { e.Kernel, e.Initrds = "", []string{"/media/debian-13-x86_64/initrd.gz"} })
	seed.Entry(t, gdb, "Only its shim", func(e *models.BootEntry) { e.Kernel, e.Shim = "http://10.20.0.9/linux", "/media/ours/shim.efi" })
	seed.Entry(t, gdb, "Of another server", boots("http://10.20.0.9/media/another/linux"))
	seed.Entry(t, gdb, "A menu", func(e *models.BootEntry) {
		e.Method, e.Kernel, e.Script = models.MethodScript, "", "#!ipxe\nkernel /media/rescue/linux\n"
	})

	faults := testsupport.FaultsIn(t, gdb)
	missing := func() ([]media.Missing, error) { return media.MissingFor(gdb, known) }
	faults.Each(t, func() error { _, err := missing(); return err })
	check.Equal(t, "what is missing", check.Must[[]media.Missing](t)(missing()), []media.Missing{
		{Slug: "coming", Entries: []string{"On its way"}},
		{Slug: "debian-13-x86_64", Entries: []string{"web2", "web10"}, Label: "Debian 13 (Trixie) for x86_64"},
		{Slug: "ours", Entries: []string{"Only its shim"}},
	})
}
