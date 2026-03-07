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
	"bytes"
	"log/slog"
	"strings"
	"sync"
	"testing"

	"gorm.io/gorm"

	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/library"
	"github.com/gonetboot/netboot/services/templates"
	"github.com/gonetboot/netboot/testsupport"
	"github.com/gonetboot/netboot/testsupport/check"
	"github.com/gonetboot/netboot/testsupport/seed"
)

// version is what some version of Netboot comes with: files by their names, with their text.
func version(starters, snippets map[string]string) *library.Library {
	files := func(from map[string]string, format models.Format) []library.File {
		var all []library.File
		for _, name := range []string{"debian", "fedora", "disk", "report"} {
			if text, has := from[name]; has {
				all = append(all, library.File{Name: name, Format: format, Comment: "About " + name + ".", Text: text})
			}
		}
		return all
	}
	return &library.Library{Starters: files(starters, models.FormatPreseed), Snippets: files(snippets, models.FormatAny)}
}

// starting starts a server of that version, and returns what it had to say.
func starting(t *testing.T, gdb *gorm.DB, files *library.Library) string {
	t.Helper()
	var said bytes.Buffer
	log := slog.New(slog.NewTextHandler(&said, &slog.HandlerOptions{ReplaceAttr: func(_ []string, a slog.Attr) slog.Attr {
		if a.Key == slog.TimeKey || a.Key == slog.LevelKey {
			return slog.Attr{}
		}
		return a
	}}))
	check.OK(t, templates.New(gdb, log, files).Bring(t.Context()))
	return said.String()
}

// here is the text of all files there are, by their names.
func here(t *testing.T, gdb *gorm.DB) map[string]string {
	t.Helper()
	all := map[string]string{}
	for _, table := range []string{"templates", "snippets"} {
		var rows []models.Template
		check.OK(t, gdb.Table(table).Find(&rows).Error)
		for _, row := range rows {
			all[row.Name] = row.Body
		}
	}
	return all
}

func TestANewServerGetsTheStarterFilesOnce(t *testing.T) {
	t.Parallel()
	gdb := testsupport.OpenDB(t)
	files := version(map[string]string{"debian": "d1", "fedora": "f1"}, map[string]string{"disk": "k1"})
	service, faults := templates.New(gdb, testsupport.Logger(), files), testsupport.FaultsIn(t, gdb)
	faults.Each(t, func() error { return service.Bring(t.Context()) })
	check.Equal(t, "what is here", here(t, gdb), map[string]string{"debian": "d1", "fedora": "f1", "disk": "k1"})

	var debian models.Template
	check.OK(t, gdb.Take(&debian, "name = ?", "debian").Error)
	check.Equal(t, "its format", debian.Format, models.FormatPreseed)
	check.Equal(t, "what is said of it", debian.Comment, "About debian.")
	check.Equal(t, "which one it was", debian.Starter, "debian")

	check.Equal(t, "what the next start says", starting(t, gdb, files), "")
	var after models.Template
	check.OK(t, gdb.Take(&after, debian.ID).Error)
	check.Equal(t, "it is not touched by the next start", after, debian)

	newer := templates.New(gdb, testsupport.Logger(), version(map[string]string{"debian": "d2", "fedora": "f1"}, nil))
	faults.Each(t, func() error { return newer.Bring(t.Context()) })
	check.Equal(t, "Debian's in the next version", here(t, gdb)["debian"], "d2")
}

func TestANewVersionBringsWhatNobodyHasChangedUpToDate(t *testing.T) {
	t.Parallel()
	gdb := testsupport.OpenDB(t)
	check.Equal(t, "what the first start says",
		starting(t, gdb, version(map[string]string{"debian": "d1", "fedora": "f1"}, map[string]string{"disk": "k1"})),
		"msg=\"starter files added\" files=\"disk, debian, fedora\"\n")

	check.OK(t, gdb.Model(&models.Template{}).Where("name = ?", "debian").Update("body", "mine").Error)
	check.OK(t, gdb.Model(&models.Template{}).Where("name = ?", "fedora").Update("name", "Fedora 43").Error)
	newer := version(map[string]string{"debian": "d2", "fedora": "f2"}, map[string]string{"disk": "k2", "report": "r1"})
	check.Equal(t, "what the newer one says", starting(t, gdb, newer),
		"msg=\"starter files added\" files=report\nmsg=\"starter files brought up to date\" files=\"disk, fedora\"\n")
	check.Equal(t, "what is here", here(t, gdb), map[string]string{"debian": "mine", "Fedora 43": "f2", "disk": "k2", "report": "r1"})

	// It says what it said when it came, so it is as it came again.
	check.OK(t, gdb.Model(&models.Template{}).Where("name = ?", "debian").Update("body", "d1").Error)
	check.Contains(t, starting(t, gdb, newer), "up to date\" files=debian")
	check.Equal(t, "Debian's", here(t, gdb)["debian"], "d2")

	newest := version(map[string]string{"debian": "d3", "fedora": "f2"}, map[string]string{"disk": "k3", "report": "r1"})
	check.Equal(t, "what the one after that says", starting(t, gdb, newest),
		"msg=\"starter files brought up to date\" files=\"disk, debian\"\n")
	check.Equal(t, "what is here then", here(t, gdb), map[string]string{"debian": "d3", "Fedora 43": "f2", "disk": "k3", "report": "r1"})
}

func TestWhatHadToBeDoneAgainIsDoneAndSaidOnce(t *testing.T) {
	t.Parallel()
	gdb := testsupport.OpenDB(t)
	faults := testsupport.FaultsIn(t, gdb)
	files := version(map[string]string{"debian": "d1"}, map[string]string{"disk": "k1"})
	for n := 1; ; n++ {
		faults.Again(n)
		said := starting(t, gdb, files)
		again := faults.Off()
		check.Equal(t, "what it says", said, "msg=\"starter files added\" files=\"disk, debian\"\n")
		check.Equal(t, "what is here", here(t, gdb), map[string]string{"debian": "d1", "disk": "k1"})
		if !again {
			check.True(t, "there was something to do again", n > 5)
			return
		}
		for _, table := range []any{&models.Template{}, &models.Snippet{}, &models.Setting{}} {
			check.OK(t, gdb.Delete(table, "1 = 1").Error)
		}
	}
}

func TestWhatWasDeletedDoesNotComeBack(t *testing.T) {
	t.Parallel()
	gdb := testsupport.OpenDB(t)
	starting(t, gdb, version(map[string]string{"debian": "d1", "fedora": "f1"}, map[string]string{"disk": "k1"}))
	check.OK(t, gdb.Delete(&models.Template{}, "name = ?", "debian").Error)
	check.OK(t, gdb.Delete(&models.Snippet{}, "name = ?", "disk").Error)
	check.Equal(t, "what a newer one says", starting(t, gdb, version(map[string]string{"debian": "d2", "fedora": "f1"}, map[string]string{"disk": "k2"})), "")
	check.Equal(t, "what is here", here(t, gdb), map[string]string{"fedora": "f1"})
}

func TestAFileOfSomebodysOwnIsLeftAlone(t *testing.T) {
	t.Parallel()
	gdb := testsupport.OpenDB(t)
	seed.Template(t, gdb, "Debian", func(own *models.Template) { own.Body = "mine" })
	files := version(map[string]string{"debian": "d1", "fedora": "f1"}, nil)
	check.Contains(t, starting(t, gdb, files), "there is something else by its name here\" file=debian")
	check.Equal(t, "what is here", here(t, gdb), map[string]string{"Debian": "mine", "fedora": "f1"})
	check.Equal(t, "it is said once", starting(t, gdb, files), "")
}

func TestServersThatStartTogetherPutThemInOnce(t *testing.T) {
	t.Parallel()
	gdb := testsupport.OpenDB(t)
	files := version(map[string]string{"debian": "d1", "fedora": "f1"}, map[string]string{"disk": "k1", "report": "r1"})
	var all sync.WaitGroup
	failed := make([]error, 4)
	for n := range failed {
		all.Go(func() { failed[n] = templates.New(gdb, testsupport.Logger(), files).Bring(t.Context()) })
	}
	all.Wait()
	for _, err := range failed {
		check.OK(t, err)
	}
	check.Equal(t, "how many there are", len(here(t, gdb)), 4)
}

func TestWhatNetbootComesWithFitsIn(t *testing.T) {
	t.Parallel()
	gdb := testsupport.OpenDB(t)
	files := check.Must[*library.Library](t)(library.Load())
	starting(t, gdb, files)
	kept := here(t, gdb)
	for _, file := range append(files.Starters, files.Snippets...) {
		check.True(t, file.Name+" is here as it is", kept[file.Name] == file.Text)
		check.True(t, file.Name+" is whole", strings.TrimSpace(file.Text) != "")
	}
}

func TestAStarterIsFoundWhateverItIsCalledSince(t *testing.T) {
	t.Parallel()
	gdb := testsupport.OpenDB(t)
	files := version(map[string]string{"debian": "d1", "fedora": "f1"}, nil)
	service := templates.New(gdb, testsupport.Logger(), files)
	own := seed.Template(t, gdb, "mine")
	starting(t, gdb, files)
	check.OK(t, gdb.Model(&models.Template{}).Where("name = ?", "debian").Update("name", "Servers").Error)
	check.OK(t, gdb.Model(own).Update("name", "debian").Error)
	check.OK(t, gdb.Delete(&models.Template{}, "name = ?", "fedora").Error)

	testsupport.FaultsIn(t, gdb).Each(t, func() error {
		found, err := service.Starter(t.Context(), "debian")
		if err == nil {
			check.Equal(t, "Debian's", found.Name, "Servers")
			check.Equal(t, "what is in it, which nobody asked", found.Body, "")
		}
		return err
	})
	check.True(t, "one that was deleted is not there", check.Must[*models.Template](t)(service.Starter(t.Context(), "fedora")) == nil)
	seed.Template(t, gdb, "fedora")
	check.Equal(t, "somebody's own is as good", check.Must[*models.Template](t)(service.Starter(t.Context(), "fedora")).Name, "fedora")
}

func TestARecordThatCannotBeReadIsSaid(t *testing.T) {
	t.Parallel()
	gdb := testsupport.OpenDB(t)
	check.OK(t, gdb.Create(&models.Setting{Name: "library.given", Value: "{"}).Error)
	check.Fails(t, templates.New(gdb, testsupport.Logger(), version(nil, nil)).Bring(t.Context()), "put in the starter files: read which ones there were")
}
