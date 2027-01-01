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
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/media"
	"github.com/gonetboot/netboot/testsupport"
	"github.com/gonetboot/netboot/testsupport/check"
	"github.com/gonetboot/netboot/testsupport/seed"
)

func boots(kernel string) func(*models.BootEntry) {
	return func(e *models.BootEntry) { e.Kernel = kernel }
}

func set(entry uint64) func(*models.Group) {
	return func(g *models.Group) { g.BootEntryID = &entry }
}

func TestASystemThatSomethingBootsStays(t *testing.T) {
	h := start(t)
	got := h.got(debian)
	own := seed.Entry(t, h.db, "Debian for tests", boots("/media/debian-13-x86_64/boot/vmlinuz"))
	script := seed.Entry(t, h.db, "A menu", func(e *models.BootEntry) {
		e.Kernel, e.Method, e.Script = "", models.MethodScript, "#!ipxe\nkernel {{ base_url }}/media/debian-13-x86_64/boot/vmlinuz\n"
	})
	elsewhere := seed.Entry(t, h.db, "Of another server", boots("http://10.20.0.9/media/debian-13-x86_64/boot/vmlinuz"))
	longer := seed.Entry(t, h.db, "Another system", boots("/media/debian-13-x86_64-of-ours/vmlinuz"))
	for _, not := range []*models.BootEntry{elsewhere, longer} {
		seed.Group(t, h.db, not.Name, set(not.ID))
	}

	web := seed.Group(t, h.db, "Web servers", set(*got.EntryID))
	lab := seed.Group(t, h.db, "Lab", set(script.ID))
	seed.Machine(t, h.db, "web01", func(m *models.Machine) { m.GroupID = &web.ID })
	seed.Machine(t, h.db, "lab01", func(m *models.Machine) { m.GroupID = &lab.ID })
	bench := seed.Machine(t, h.db, "bench01", func(m *models.Machine) { m.BootEntryID = &own.ID })

	now := h.now(got.ID)
	var machines, groups, goes []string
	for _, m := range now.Machines {
		machines = append(machines, m.Name)
	}
	for _, g := range now.Groups {
		groups = append(groups, g.Name)
	}
	for _, e := range now.Entries {
		goes = append(goes, e.Name)
	}
	check.Equal(t, "who boots it", [][]string{machines, groups}, [][]string{{"bench01", "lab01", "web01"}, {"Lab", "Web servers"}})
	check.Equal(t, "the boot entry that came with it", *now.EntryID, *got.EntryID)
	check.Equal(t, "those that would go with it", goes, []string{"Debian 13", "Debian for tests"})
	check.Equal(t, "what the list says", len(check.Must[[]media.System](t)(h.List(t.Context()))[0].Machines), 3)

	refused := func(words string) {
		t.Helper()
		err := h.Delete(h.as("alice"), got.ID)
		check.Code(t, err, apierr.CodeInUse)
		check.Fails(t, err, words)
		check.Equal(t, "its files", len(h.files()), 2)
		check.Equal(t, "what machines can boot", len(h.entries()), 5)
	}
	refused("It is still set for the groups Lab and Web servers and the machine bench01.")
	check.OK(t, h.db.Delete(bench).Error)
	check.OK(t, h.db.Model(web).Update("boot_entry_id", nil).Error)
	refused("It is still set for the group Lab.") // though this one only mentions it
	check.OK(t, h.db.Model(lab).Update("boot_entry_id", nil).Error)

	check.OK(t, h.Delete(h.as("alice"), got.ID))
	check.Equal(t, "its files are gone", []texts{h.files(), h.onItsWay()}, []texts{{}, {}})
	check.Equal(t, "what somebody has written stays, and what is about others", h.entries(), []string{"A menu", "Of another server", "Another system"})
	for _, err := range []error{h.Delete(t.Context(), got.ID), h.Cancel(t.Context(), got.ID)} {
		check.Code(t, err, apierr.CodeNotFound)
	}
	_, err := h.Again(t.Context(), got.ID, nil)
	check.Code(t, err, apierr.CodeNotFound)

	h.is(h.got(debian), models.MediaReady, "")
	check.Equal(t, "it can be got again", len(h.files()), 2)
}

func TestWhatIsOnItsWayCanBeStopped(t *testing.T) {
	h := start(t)
	// Somebody has prepared this for when it is there.
	seed.Entry(t, h.db, "Our Debian", boots("/media/debian-13-x86_64/boot/vmlinuz"))
	for name, stop := range map[string]func(id uint64) error{
		"cancelled": func(id uint64) error { return h.Cancel(h.as("alice"), id) },
		"removed":   func(id uint64) error { return h.Delete(h.as("alice"), id) },
	} {
		halfway, goOn := h.mirror.holds()
		added := check.Must[*media.System](t)(h.Add(h.as("alice"), debian))
		halfway()
		check.OK(t, stop(added.ID))
		goOn()
		_, err := h.Get(t.Context(), added.ID)
		check.Code(t, err, apierr.CodeNotFound)
		check.Equal(t, name+": what is left of it", []texts{h.files(), h.onItsWay()}, []texts{{}, {}})
		check.Equal(t, name+": what machines can boot", h.entries(), []string{"Our Debian"})
	}
}

func TestWhatIsStoppedAtTheVeryEndLeavesNothingEither(t *testing.T) {
	h := start(t)
	halfway, goOn := h.mirror.holds()
	h.Patience(time.Hour, time.Hour)
	added := check.Must[*media.System](t)(h.Add(h.as("alice"), debian))
	halfway()
	// The database goes away when all is done but for the row to say so.
	check.OK(t, h.db.Callback().Update().Before("*").Register("test:away", func(tx *gorm.DB) {
		if tx.Statement.Table == "media" {
			_ = tx.AddError(testsupport.ErrDatabase)
		}
	}))
	goOn()
	for !strings.Contains(strings.Join(h.said(), "\n"), "the database did not answer for a system that is on its way, and is asked again") {
		time.Sleep(time.Millisecond)
	}
	check.Equal(t, "what is here by then", []any{len(h.files()), h.entries()}, []any{2, []string{"Debian 13"}})
	check.OK(t, h.Cancel(h.as("alice"), added.ID))
	check.Equal(t, "what is left", []any{h.files(), h.onItsWay(), h.entries()}, []any{texts{}, texts{}, []string{}})
}

func TestGettingItAgainCanBeStopped(t *testing.T) {
	h := start(t)
	got := h.got(debian)
	group := seed.Group(t, h.db, "Web servers", set(*got.EntryID))
	halfway, goOn := h.mirror.holds()
	check.Must[*media.System](t)(h.Again(h.as("ben"), got.ID, nil))
	halfway()
	// What cannot be removed goes on coming.
	check.Code(t, h.Delete(h.as("ben"), got.ID), apierr.CodeInUse)
	h.is(h.now(got.ID), models.MediaComing, "")
	check.OK(t, h.Cancel(h.as("ben"), got.ID))
	goOn()
	now := h.now(got.ID)
	h.is(now, models.MediaReady, "")
	check.Equal(t, "it is as it was", []any{now.Origin.By, now.Again, len(h.files()), h.onItsWay()}, []any{"alice", (*models.Origin)(nil), 2, texts{}})
	check.OK(t, h.Cancel(h.as("ben"), got.ID)) // which is nothing to stop any more

	// It can be removed while it comes again, if nothing boots it.
	check.OK(t, h.db.Delete(group).Error)
	halfway, goOn = h.mirror.holds()
	check.Must[*media.System](t)(h.Again(h.as("ben"), got.ID, nil))
	halfway()
	check.OK(t, h.Delete(h.as("ben"), got.ID))
	goOn()
	check.Equal(t, "nothing is left", []any{h.files(), h.onItsWay(), h.entries()}, []any{texts{}, texts{}, []string{}})
}

func TestWhatAnotherVersionNoLongerKnowsCanOnlyBeRemoved(t *testing.T) {
	h := start(t)
	got := h.got(debian)
	check.OK(t, h.db.Model(&models.Media{ID: got.ID}).Update("version", "3").Error)
	_, err := h.Again(h.as("alice"), got.ID, nil)
	check.Fails(t, err, "Debian 13 is no longer among the systems that this server knows.")
	check.OK(t, h.Delete(h.as("alice"), got.ID))
}

func TestFilesThatCannotBeMovedStay(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("nothing can be forbidden there")
	}
	h := start(t)
	got := h.got(debian)
	folder := filepath.Join(h.data, "media")
	check.OK(t, os.Chmod(folder, 0o500)) //nolint:gosec // nobody may write
	t.Cleanup(func() { _ = os.Chmod(folder, 0o700) })
	check.True(t, "that is an error", h.Delete(h.as("alice"), got.ID) != nil)
	h.is(h.now(got.ID), models.MediaReady, "")
	check.Equal(t, "it can still be booted", h.entries(), []string{"Debian 13"})

	check.Must[*media.System](t)(h.Again(h.as("alice"), got.ID, nil))
	h.is(h.ended(got.ID), models.MediaFailed, "Something went wrong on this server. Its log says what.")
	check.Equal(t, "and its files are there", len(h.files()), 2)

	// Of one that never was here nothing can be booted, so there is no boot entry for it either.
	h.is(h.got(media.Want{System: "ubuntu", Version: "24.04", Arch: models.ArchX8664, From: debian.From}), models.MediaFailed,
		"Something went wrong on this server. Its log says what.")
	check.Equal(t, "what machines can boot", h.entries(), []string{"Debian 13"})
}
