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
	"fmt"
	"testing"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/library"
	"github.com/gonetboot/netboot/services/templates"
	"github.com/gonetboot/netboot/testsupport"
	"github.com/gonetboot/netboot/testsupport/check"
	"github.com/gonetboot/netboot/testsupport/seed"
)

// states is what there is of each starter file.
func (d *desk) states() map[string]templates.State {
	d.t.Helper()
	files, snippets, err := d.StarterFiles(d.t.Context())
	check.OK(d.t, err)
	all := map[string]templates.State{}
	for _, one := range append(files, snippets...) {
		all[one.Name] = one.State
	}
	return all
}

func (d *desk) rename(from, to string) {
	d.t.Helper()
	for _, table := range []any{&models.Template{}, &models.Snippet{}} {
		check.OK(d.t, d.db.Model(table).Where("name = ?", from).Update("name", to).Error)
	}
}

func (d *desk) drop(names ...string) {
	d.t.Helper()
	for _, table := range []any{&models.Template{}, &models.Snippet{}} {
		check.OK(d.t, d.db.Delete(table, "name IN ?", names).Error)
	}
}

// shipped is a library in which one snippet includes another.
func shipped() *library.Library {
	return version(
		map[string]string{"debian": "{% include \"disk\" %}\n", "fedora": "text\n"},
		map[string]string{"disk": "lsblk\n{% include \"report\" %}\n", "report": "curl\n"},
	)
}

func TestWhatThereIsOfTheStarterFiles(t *testing.T) {
	d := start(t, shipped())
	check.OK(t, d.Bring(t.Context()))
	check.Equal(t, "at first", d.states(), map[string]templates.State{
		"debian": templates.Here, "fedora": templates.Here, "disk": templates.Here, "report": templates.Here,
	})

	d.rename("debian", "Servers")
	check.OK(t, d.db.Model(&models.Snippet{}).Where("name = ?", "report").Update("body", "mine\n").Error)
	d.drop("fedora", "disk")
	own := seed.Template(t, d.db, "Fedora")
	starter := check.Must[*models.Template](t)(d.Starter(t.Context(), "debian"))
	for id, icon := range map[uint64]string{starter.ID: "proxmox", own.ID: "rocky"} {
		seed.Entry(t, d.db, icon, func(e *models.BootEntry) { e.Icon, e.TemplateID = icon, &id })
	}
	check.Equal(t, "then", d.states(), map[string]templates.State{
		"debian": templates.Here, "fedora": templates.KeptOut, "disk": templates.Gone, "report": templates.Changed,
	})
	files := survives(d, func() ([]templates.StarterFile, error) {
		files, _, err := d.StarterFiles(t.Context())
		return files, err
	})
	check.Equal(t, "what keeps it out", files[1].ID, own.ID)
	check.Equal(t, "what it is here", files[0].ID, starter.ID)
	check.Equal(t, "whose they are", []string{files[0].System, files[1].System}, []string{"proxmox", ""})

	seed.Snippet(t, d.db, "Disk!")
	check.Equal(t, "an include would find somebody's own", d.states()["disk"], templates.KeptOut)
}

func TestAStarterFileIsPutBackWithTheSnippetsItNeeds(t *testing.T) {
	d := start(t, shipped())
	check.OK(t, d.Bring(t.Context()))
	d.drop("debian", "fedora", "disk", "report")

	survives(d, func() (any, error) { return nil, d.PutBack(t.Context(), []string{"debian"}) })
	check.Equal(t, "what is here", here(t, d.db), map[string]string{
		"debian": "{% include \"disk\" %}\n", "disk": "lsblk\n{% include \"report\" %}\n", "report": "curl\n",
	})
	check.Equal(t, "what the log says", d.said(), `starter files put back: files="debian, disk, report"`)
	check.Equal(t, "it is as it came", d.states()["debian"], templates.Here)
	check.OK(t, d.PutBack(t.Context(), []string{"disk"}))
	check.Equal(t, "what the log says of one that was here", d.said(), `starter files put back: files="debian, disk, report"`)

	// A new version goes on with it.
	newer := version(map[string]string{"debian": "newer\n"}, nil)
	check.OK(t, templates.New(d.db, testsupport.Logger(), newer).Bring(t.Context()))
	check.Equal(t, "Debian's in the next version", here(t, d.db)["debian"], "newer\n")
}

func TestWhatIsHereStaysAsItIsWhenAFileIsPutBack(t *testing.T) {
	d := start(t, shipped())
	check.OK(t, d.Bring(t.Context()))
	check.OK(t, d.db.Model(&models.Template{}).Where("name = ?", "fedora").Update("body", "mine\n").Error)
	d.drop("debian", "disk", "report")
	seed.Snippet(t, d.db, "Disk", func(s *models.Snippet) { s.Body = "mine too\n" })
	check.OK(t, d.PutBack(t.Context(), []string{"fedora", "debian"}))
	check.Equal(t, "what is here", here(t, d.db), map[string]string{
		"fedora": "mine\n", "debian": "{% include \"disk\" %}\n", "Disk": "mine too\n", "report": "curl\n",
	})

	d.drop("debian", "report")
	seed.Template(t, d.db, "Debian")
	for _, c := range []struct {
		names []string
		code  apierr.Code
		words string
	}{
		{nil, apierr.CodeInvalid, "Say which of them to put back."},
		{[]string{"report", "nonsense"}, apierr.CodeNotFound, "There is no starter file called nonsense."},
		{[]string{"report", "debian"}, apierr.CodeConflict, "There is a template of your own called Debian. Give that another name first."},
		{[]string{"disk"}, apierr.CodeConflict, "There is a snippet of your own called Disk."},
	} {
		err := d.PutBack(t.Context(), c.names)
		check.Code(t, err, c.code)
		check.Fails(t, err, c.words)
	}
	check.Equal(t, "nothing came of those", d.states()["report"], templates.Gone)
}

func TestEachFileThatNetbootComesWithCanBePutBackByItself(t *testing.T) {
	files := check.Must[*library.Library](t)(library.Load())
	d := start(t, files)
	for _, file := range files.Starters {
		check.OK(t, d.PutBack(t.Context(), []string{file.Name}))
		snippets := check.Must[[]snippet](t)(d.Snippets(t.Context()))
		for _, one := range snippets {
			check.True(t, fmt.Sprintf("%s needs %s", file.Name, one.Name), one.IncludedBy != nil || one.ForWindows && file.Format == models.FormatUnattend)
		}
		check.OK(t, d.db.Delete(&models.Template{}, "1 = 1").Error)
		check.OK(t, d.db.Delete(&models.Snippet{}, "1 = 1").Error)
	}
	check.Equal(t, "what one of them says", check.Must[string](t)(d.StarterText("rhel-kickstart")), files.Starters[2].Text)
	check.Equal(t, "what a snippet says", check.Must[string](t)(d.StarterText("find-disk")), files.Snippets[2].Text)
	_, err := d.StarterText("nonsense")
	check.Code(t, err, apierr.CodeNotFound)
}

func TestAFileThatSaysWhatItsStarterSaysIsKeptUpToDateAgain(t *testing.T) {
	d := start(t, shipped())
	check.OK(t, d.Bring(t.Context()))
	files, snippets, err := d.StarterFiles(t.Context())
	check.OK(t, err)
	id, piece := files[1].ID, snippets[0].ID
	mine := check.Must[*file](t)(d.Change(t.Context(), id, change{Name: new("Servers"), Body: new("mine\n")}))
	check.Equal(t, "it is not as it came", mine.AsItCame, false)

	// The server is newer than what this file came with, and brought nothing into it.
	next := version(map[string]string{"debian": "d2\n", "fedora": "f2\n"}, map[string]string{"disk": "k2\n", "report": "r2\n"})
	newer := &desk{Service: templates.New(d.db, testsupport.Logger(), next), t: t, db: d.db, log: d.log, faults: d.faults}
	check.OK(t, newer.Bring(t.Context()))
	check.Equal(t, "what is in it", newer.got(id).Body, "mine\n")
	again := survives(newer, func() (*file, error) { return newer.Change(t.Context(), id, change{Body: new("f2\n")}) })
	check.Equal(t, "it is as it came", again.AsItCame, true)
	changed := check.Must[*snippet](t)(newer.ChangeSnippet(t.Context(), piece, change{Body: new("mine\n")}))
	check.Equal(t, "a snippet is not", changed.AsItCame, false)
	changed = check.Must[*snippet](t)(newer.ChangeSnippet(t.Context(), piece, change{Body: new("k2\n")}))
	check.Equal(t, "and is again", changed.AsItCame, true)

	newest := version(map[string]string{"debian": "d2\n", "fedora": "f3\n"}, map[string]string{"disk": "k3\n", "report": "r2\n"})
	check.OK(t, templates.New(d.db, testsupport.Logger(), newest).Bring(t.Context()))
	check.Equal(t, "what is here", here(t, d.db), map[string]string{"debian": "d2\n", "Servers": "f3\n", "disk": "k3\n", "report": "r2\n"})
}

func TestAnUnreadableRecordOfTheStarterFilesIsSaid(t *testing.T) {
	d := start(t, shipped())
	check.OK(t, d.db.Create(&models.Setting{Name: "library.given", Value: "{"}).Error)
	_, _, err := d.StarterFiles(t.Context())
	check.Fails(t, err, "read which ones there were")
	check.Fails(t, d.PutBack(t.Context(), []string{"debian"}), "read which ones there were")
}
