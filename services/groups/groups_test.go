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

package groups_test

import (
	"io"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/db"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/groups"
	"github.com/gonetboot/netboot/services/installs"
	"github.com/gonetboot/netboot/services/logbook"
	"github.com/gonetboot/netboot/services/states"
	"github.com/gonetboot/netboot/services/variables"
	"github.com/gonetboot/netboot/testsupport"
	"github.com/gonetboot/netboot/testsupport/check"
	"github.com/gonetboot/netboot/testsupport/seed"
)

type (
	change = groups.Change
	texts  = map[string]string
)

// here is the service with something that installs, something that only starts, and something
// that is not finished.
type here struct {
	*groups.Service

	t        *testing.T
	db       *gorm.DB
	installs *installs.Service
	log      *logbook.Book
	debian   *models.BootEntry
	memtest  *models.BootEntry
	rescue   *models.BootEntry
}

func start(t *testing.T) *here {
	t.Helper()
	t.Parallel()
	gdb, book := testsupport.OpenDB(t), &logbook.Book{}
	log := slog.New(book.Keep(slog.NewTextHandler(io.Discard, nil)))
	answers := seed.Template(t, gdb, "debian-preseed")
	asks := installs.New(gdb, log)
	return &here{
		Service: groups.New(gdb, log, states.New(gdb), asks), t: t, db: gdb, installs: asks, log: book,
		debian:  seed.Entry(t, gdb, "Debian 13", func(e *models.BootEntry) { e.Icon, e.TemplateID = "debian", &answers.ID }),
		memtest: seed.Entry(t, gdb, "Memtest86+ 7"),
		rescue:  seed.Entry(t, gdb, "Rescue shell", func(e *models.BootEntry) { e.Kernel = "" }),
	}
}

func (h *here) added(name string, more change) *groups.Group {
	h.t.Helper()
	more.Name = &name
	return check.Must[*groups.Group](h.t)(h.Add(h.t.Context(), more))
}

func (h *here) changed(id uint64, to change) *groups.Group {
	h.t.Helper()
	return check.Must[*groups.Group](h.t)(h.Change(h.t.Context(), id, to))
}

// machine puts a machine into a group, which may boot something of its own.
func (h *here) machine(name string, group *groups.Group, own *models.BootEntry) *models.Machine {
	h.t.Helper()
	return seed.Machine(h.t, h.db, name, func(m *models.Machine) {
		m.GroupID = &group.ID
		if own != nil {
			m.BootEntryID = &own.ID
		}
	})
}

// are is how the machines of a group are doing.
func (h *here) are(id uint64) map[string]states.State {
	h.t.Helper()
	all := map[string]states.State{}
	for _, m := range check.Must[*groups.Group](h.t)(h.Get(h.t.Context(), id)).Machines {
		all[m.Name] = m.State
	}
	return all
}

func TestGroupsThatNeedSomebodyComeFirst(t *testing.T) {
	h := start(t)
	boots := change{BootEntryID: new(&h.debian.ID)}
	stopped := func(m *models.Machine) {
		seed.Install(t, h.db, m, h.debian, func(i *models.Install) { i.Outcome, i.EndedAt = models.OutcomeStopped, new(db.Now()) })
	}
	for _, name := range []string{"Empty", "Bench 10", "Bench 9", "Storage", "Web servers"} {
		group := h.added(name, boots)
		size := map[string]int{"Empty": 0, "Web servers": 3, "Storage": 1}
		for i := range size[name] {
			h.machine(strings.ToLower(name[:3])+string(rune('1'+i)), group, nil)
		}
		if name == "Storage" {
			stopped(h.machine("sto0", group, nil))
		}
		if strings.HasPrefix(name, "Bench") {
			h.machine("of "+name, group, h.memtest)
		}
	}

	all := check.Must[[]groups.Group](t)(h.List(t.Context()))
	var order []string
	for _, group := range all {
		order = append(order, group.Name)
	}
	check.Equal(t, "the order", order, []string{"Storage", "Web servers", "Bench 9", "Bench 10", "Empty"})
	check.Equal(t, "what the first one boots", []string{all[0].BootEntry.Name, all[0].BootEntry.Icon}, []string{"Debian 13", "debian"})
	check.Equal(t, "who is in it", []string{all[0].Machines[0].Name, all[0].Machines[1].Name}, []string{"sto0", "sto1"})
	check.Equal(t, "how that is doing", all[0].Machines[0].State, states.Stopped)
	check.Equal(t, "what one of another boots by itself", all[2].Machines[0].System, "Memtest86+ 7")
}

func TestAGroupIsKeptAsItWasMeant(t *testing.T) {
	h := start(t)
	web := h.added(" Web servers ", change{
		Description: new(" The public\r\nfront ends "), BootEntryID: new(&h.debian.ID), Cmdline: new(" console=ttyS0,115200 \\\n quiet "),
		Variables: &texts{"disk": "sda", "packages": " htop nginx "}, Paused: new(true),
	})
	kept := []any{web.Name, web.Description, *web.BootEntryID, web.Cmdline, web.Variables, web.Paused}
	check.Equal(t, "what is kept", kept, []any{
		"Web servers", "The public\nfront ends", h.debian.ID, "console=ttyS0,115200 quiet", texts{"disk": "/dev/sda", "packages": "htop nginx"}, true,
	})
	check.Equal(t, "what it boots", web.BootEntry.Name, "Debian 13")
	got := check.Must[*groups.Group](t)(h.Get(t.Context(), web.ID))
	check.Equal(t, "as it is read again", got.Group, web.Group)

	// What nobody spoke of stays.
	before := web.CreatedAt.Add(-time.Hour)
	check.OK(t, h.db.Model(&models.Group{}).Where("id = ?", web.ID).UpdateColumn("updated_at", before).Error)
	got = h.changed(web.ID, change{Paused: new(false), BootEntryID: new(&h.memtest.ID)})
	check.Equal(t, "what is another now", []any{got.Paused, got.BootEntry.Name}, []any{false, "Memtest86+ 7"})
	check.Equal(t, "what stayed", []any{got.Name, got.Description, got.Cmdline, got.Variables}, []any{web.Name, web.Description, web.Cmdline, web.Variables})
	check.True(t, "it says when it was changed, and when it was made", got.UpdatedAt.After(before) && got.CreatedAt.Equal(web.CreatedAt))

	got = h.changed(web.ID, change{BootEntryID: new((*uint64)(nil)), Description: new(""), Cmdline: new(""), Variables: &texts{}})
	check.True(t, "each decides for itself", got.BootEntryID == nil && got.BootEntry == nil)
	check.Equal(t, "and nothing is added", []any{got.Description, got.Cmdline, got.Variables}, []any{"", "", texts{}})
	check.Equal(t, "one that nothing is said of", h.added("Databases", change{}).Variables, texts{})
}

func TestWhatIsWrongWithAGroupIsSaidAllAtOnce(t *testing.T) {
	h := start(t)
	_, err := h.Add(t.Context(), change{
		Name: new(" "), Description: new("a\x00b"), BootEntryID: new(new(uint64(404))), Cmdline: new(strings.Repeat("a", 2049)),
		Variables: &texts{"firmware": "legacy"},
	})
	for field, why := range map[string]string{
		"name": "It needs a name.", "description": "cannot be seen", "boot_entry_id": "This boot entry is not here.",
		"cmdline": "2048 characters", "variables": "firmware is uefi or bios.",
	} {
		check.Field(t, err, field, why)
	}
	check.Equal(t, "nothing else", len(slices.Collect(maps.Keys(apierr.FieldsOf(err)))), 5)
	check.Equal(t, "what was kept of it", len(check.Must[[]groups.Group](t)(h.List(t.Context()))), 0)
}

func TestADraftIsCheckedAndNotSaved(t *testing.T) {
	h := start(t)
	web := h.added("Web servers", change{})
	got := check.Must[*models.Group](t)(h.Draft(t.Context(), web.ID, change{Cmdline: new(" quiet "), BootEntryID: new(&h.debian.ID)}))
	check.Equal(t, "what it would be", []string{got.Name, got.Cmdline, got.BootEntry.Name}, []string{"Web servers", "quiet", "Debian 13"})
	is := check.Must[*groups.Group](t)(h.Get(t.Context(), web.ID))
	check.Equal(t, "what it is", []any{is.Cmdline, is.BootEntryID == nil}, []any{"", true})

	_, err := h.Draft(t.Context(), web.ID, change{Name: new("")})
	check.Field(t, err, "name", "It needs a name.")
	_, err = h.Draft(t.Context(), web.ID+1, change{})
	check.Code(t, err, apierr.CodeNotFound)
}

func TestThereIsOneOfEachNameWhateverTheCase(t *testing.T) {
	h := start(t)
	uber := h.added("Überall", change{})
	_, err := h.Add(t.Context(), change{Name: new("ÜBERALL")})
	check.Field(t, err, "name", "There is a group called Überall already.")
	other := h.added("Web servers", change{})
	_, err = h.Change(t.Context(), other.ID, change{Name: new("überall")})
	check.Field(t, err, "name", "Überall")
	_, err = h.Add(t.Context(), change{Name: new("Web-Servers")})
	check.Field(t, err, "name", "There is a group called Web servers already, and their pages would have the same address.")
	check.Equal(t, "it can be written another way itself", h.changed(uber.ID, change{Name: new("ÜBERALL")}).Name, "ÜBERALL")
}

func TestAGroupWithMachinesInItStays(t *testing.T) {
	h := start(t)
	web := h.added("Web servers", change{})
	h.machine("db01", h.added("Databases", change{}), nil)
	h.machine("web10", web, nil)
	refused := func(words string) {
		t.Helper()
		err := h.Delete(t.Context(), web.ID)
		check.Code(t, err, apierr.CodeInUse)
		check.Equal(t, "what is said", err.Error(), words)
	}
	refused("web10 is still in it. Move it to another group, or take it out.")
	for _, name := range []string{"web9", "web11", "web12", "web13"} {
		h.machine(name, web, nil)
	}
	refused("web9, web10, web11 and 2 more are still in it. Move them to another group, or take them out.")

	check.OK(t, h.db.Model(&models.Machine{}).Where("group_id = ?", web.ID).Update("group_id", nil).Error)
	check.OK(t, h.Delete(t.Context(), web.ID))
	_, err := h.Get(t.Context(), web.ID)
	check.Code(t, err, apierr.CodeNotFound)
}

func TestAllOfAGroupInstallAgain(t *testing.T) {
	h := start(t)
	web := h.added("Web servers", change{BootEntryID: new(&h.debian.ID)})
	web2 := h.machine("web2", web, nil)
	h.machine("web10", web, nil)
	bench := h.machine("bench", web, h.memtest)
	shell := h.machine("shell", web, h.rescue)
	seed.Install(t, h.db, web2, h.debian)
	elsewhere := h.added("Databases", change{BootEntryID: new(&h.debian.ID)})
	h.machine("db01", elsewhere, nil)

	asked, not, err := h.Install(t.Context(), web.ID)
	check.OK(t, err)
	check.Equal(t, "how many were asked", asked, 2)
	check.Equal(t, "which not, and why", not, []installs.NotAsked{
		{ID: bench.ID, Name: "bench", Why: "Memtest86+ 7 only starts, and installs nothing."},
		{ID: shell.ID, Name: "shell", Why: "Rescue shell is not finished, and cannot be started."},
	})
	check.Equal(t, "what they do next, the one as well that was installing", h.are(web.ID), map[string]states.State{
		"web2": states.Ready, "web10": states.Ready, "bench": states.OwnDisk, "shell": states.OwnDisk,
	})
	check.Equal(t, "nobody asked the others", h.are(elsewhere.ID), map[string]states.State{"db01": states.OwnDisk})

	nobody := h.added("Undecided", change{})
	kiosk := h.machine("kiosk", nobody, nil)
	asked, not, err = h.Install(t.Context(), nobody.ID)
	check.OK(t, err)
	check.Equal(t, "without anything to boot", []any{asked, not}, []any{0, []installs.NotAsked{{ID: kiosk.ID, Name: "kiosk", Why: "It has nothing to boot."}}})
}

func TestWhatInstallsNothingIsStartedAndNoDiskIsLost(t *testing.T) {
	h := start(t)
	bench := h.added("Bench", change{BootEntryID: new(&h.memtest.ID)})
	h.machine("bench01", bench, nil)
	web01 := h.machine("web01", bench, h.debian)

	asked, not, err := h.Start(t.Context(), bench.ID)
	check.OK(t, err)
	check.Equal(t, "how many were asked", asked, 1)
	check.Equal(t, "which not, and why", not, []installs.NotAsked{{ID: web01.ID, Name: "web01", Why: "Debian 13 would install, over all that is on its disk."}})
	check.Equal(t, "what they do next", h.are(bench.ID), map[string]states.State{"bench01": states.Ready, "web01": states.OwnDisk})
}

// Whoever has a machine start something once has not said that it may lose what is on its disk.
func TestNoMachineInstallsBecauseItsGroupWasChanged(t *testing.T) {
	h := start(t)
	group := h.added("Bench", change{BootEntryID: new(&h.memtest.ID)})
	bench := h.machine("bench01", group, nil)
	rack := h.machine("rack01", group, h.memtest)
	h.machine("spare01", group, nil)
	set := func(to *uint64) map[string]states.State {
		t.Helper()
		h.changed(group.ID, change{BootEntryID: &to})
		return h.are(group.ID)
	}
	_, _, err := h.installs.Start(t.Context(), bench.ID, rack.ID)
	check.OK(t, err)

	h.changed(group.ID, change{Description: new("In the cellar")})
	check.Equal(t, "as long as it only starts something", h.are(group.ID),
		map[string]states.State{"bench01": states.Ready, "rack01": states.Ready, "spare01": states.OwnDisk})
	check.Equal(t, "once it installs", set(&h.debian.ID),
		map[string]states.State{"bench01": states.OwnDisk, "rack01": states.Ready, "spare01": states.OwnDisk})

	// They have been asked to by now, to whatever their group installs.
	_, _, err = h.Install(t.Context(), group.ID)
	check.OK(t, err)
	ubuntu := seed.Entry(t, h.db, "Ubuntu 24.04", func(e *models.BootEntry) { e.TemplateID = h.debian.TemplateID })
	check.Equal(t, "once it installs something else", set(&ubuntu.ID),
		map[string]states.State{"bench01": states.Ready, "rack01": states.Ready, "spare01": states.Ready})
	check.Equal(t, "without anything", set(nil),
		map[string]states.State{"bench01": states.Nothing, "rack01": states.Ready, "spare01": states.Nothing})
	check.Equal(t, "and some day with something again", set(&h.debian.ID),
		map[string]states.State{"bench01": states.OwnDisk, "rack01": states.Ready, "spare01": states.OwnDisk})
}

func TestAGroupHasAnAnswerFileForItsMachines(t *testing.T) {
	h := start(t)
	usual := h.debian.TemplateID
	webs := seed.Template(t, h.db, "web-preseed")
	web := h.added("Web servers", change{BootEntryID: new(&h.debian.ID), TemplateID: new(&webs.ID)})
	check.Equal(t, "the one that it was made with", web.Template.Name, "web-preseed")
	h.machine("web01", web, nil)
	is := func() (string, states.Template) {
		t.Helper()
		got := check.Must[*groups.Group](t)(h.Get(t.Context(), web.ID))
		listed := check.Must[[]groups.Group](t)(h.List(t.Context()))[0]
		check.Equal(t, "what a list says", listed.Template, got.Template)
		if got.Template == nil {
			return "", *got.Machines[0].Template
		}
		return got.Template.Name, *got.Machines[0].Template
	}
	name, its := is()
	check.Equal(t, "what its machines get", []any{name, its}, []any{"web-preseed", states.Template{ID: webs.ID, Name: "web-preseed", Format: models.FormatPreseed, From: variables.FromGroup}})
	h.changed(web.ID, change{Description: new("The front ends")})
	name, _ = is()
	check.Equal(t, "it stays", name, "web-preseed")
	h.changed(web.ID, change{TemplateID: new((*uint64)(nil))})
	name, its = is()
	check.Equal(t, "without one", []any{name, its}, []any{"", states.Template{ID: *usual, Name: "debian-preseed", Format: models.FormatPreseed, From: variables.FromBootEntry}})

	_, err := h.Change(t.Context(), web.ID, change{TemplateID: new(new(uint64(99)))})
	check.Field(t, err, "template_id", "This answer file is not here.")
}

// Whoever has machines start something once has not said that they may lose what is on their disks.
func TestNoMachineInstallsBecauseItsGroupIsGivenAnAnswerFile(t *testing.T) {
	h := start(t)
	asks := seed.Entry(t, h.db, "Debian 12", func(e *models.BootEntry) { e.Cmdline = "url={{ autoinstall_url }}" })
	group := h.added("Bench", change{BootEntryID: new(&asks.ID)})
	bench, rack := h.machine("bench01", group, nil), h.machine("rack01", group, h.memtest)
	_, _, err := h.installs.Start(t.Context(), bench.ID, rack.ID)
	check.OK(t, err)
	set := func(file *uint64) map[string]states.State {
		t.Helper()
		h.changed(group.ID, change{TemplateID: &file})
		return h.are(group.ID)
	}
	check.Equal(t, "once it installs", set(h.debian.TemplateID), map[string]states.State{"bench01": states.OwnDisk, "rack01": states.Ready})
	_, _, err = h.Install(t.Context(), group.ID)
	check.OK(t, err)
	other := seed.Template(t, h.db, "bench-preseed")
	check.Equal(t, "asked to, and with another one", set(&other.ID), map[string]states.State{"bench01": states.Ready, "rack01": states.Ready})
	check.Equal(t, "it only starts without any", set(nil), map[string]states.State{"bench01": states.Ready, "rack01": states.Ready})
	check.Equal(t, "and some day with one again", set(&other.ID), map[string]states.State{"bench01": states.OwnDisk, "rack01": states.Ready})
}

func TestNothingIsAskedOfAGroupThatIsOff(t *testing.T) {
	h := start(t)
	web := h.added("Web servers", change{BootEntryID: new(&h.debian.ID), Paused: new(true)})
	web01 := h.machine("web01", web, nil)
	for _, ask := range []func() (int, []installs.NotAsked, error){
		func() (int, []installs.NotAsked, error) { return h.Install(t.Context(), web.ID) },
		func() (int, []installs.NotAsked, error) { return h.Start(t.Context(), web.ID) },
	} {
		_, _, err := ask()
		check.Code(t, err, apierr.CodeConflict)
		check.Equal(t, "why", err.Error(), "Network boot is off for Web servers, so nothing would happen. Switch it on first.")
	}
	h.changed(web.ID, change{Paused: new(false)})
	check.Equal(t, "it was not kept for later", h.are(web.ID), map[string]states.State{"web01": states.OwnDisk})

	// To send them to their own disks is what makes that last, once it is on again.
	check.OK(t, h.db.Model(web01).Update("next_boot", models.BootSystem).Error)
	h.changed(web.ID, change{Paused: new(true)})
	check.OK(t, h.OwnDisk(t.Context(), web.ID))
	h.changed(web.ID, change{Paused: new(false)})
	check.Equal(t, "what they do then", h.are(web.ID), map[string]states.State{"web01": states.OwnDisk})
}

func TestAllOfAGroupAreSentToTheirOwnDisks(t *testing.T) {
	h := start(t)
	web, elsewhere := h.added("Web servers", change{BootEntryID: new(&h.debian.ID)}), h.added("Databases", change{BootEntryID: new(&h.debian.ID)})
	web01, web02 := h.machine("web01", web, nil), h.machine("web02", web, nil)
	h.machine("db01", elsewhere, nil)
	check.OK(t, h.db.Model(&models.Machine{}).Where("1 = 1").Update("next_boot", models.BootSystem).Error)
	seed.Install(t, h.db, web01, h.debian)
	seed.Install(t, h.db, web02, h.debian, func(i *models.Install) { i.AnsweredAt = &i.StartedAt })

	check.OK(t, h.OwnDisk(t.Context(), web.ID))
	check.Equal(t, "the one that installs already goes on", h.are(web.ID), map[string]states.State{"web01": states.OwnDisk, "web02": states.Installing})
	check.Equal(t, "nobody asked the others", h.are(elsewhere.ID), map[string]states.State{"db01": states.Ready})
}

func TestAGroupThatNobodyIsInAsksNobody(t *testing.T) {
	h := start(t)
	empty, web := h.added("Empty", change{BootEntryID: new(&h.debian.ID)}), h.added("Web servers", change{BootEntryID: new(&h.debian.ID)})
	h.machine("web01", web, nil)
	asked, not, err := h.Install(t.Context(), empty.ID)
	check.OK(t, err)
	check.Equal(t, "who was asked", []any{asked, len(not)}, []any{0, 0})
	check.OK(t, h.OwnDisk(t.Context(), empty.ID))
	check.Equal(t, "how the others are doing", h.are(web.ID), map[string]states.State{"web01": states.OwnDisk})
}

func TestOfSeveralWithOneNameOnlyOneIsAdded(t *testing.T) {
	h := start(t)
	var wg sync.WaitGroup
	for range 6 {
		wg.Go(func() {
			if _, err := h.Add(t.Context(), change{Name: new("Web servers")}); err != nil && apierr.FieldsOf(err)["name"] == "" {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	check.Equal(t, "how many there are", len(check.Must[[]groups.Group](t)(h.List(t.Context()))), 1)
}

func TestWhatSeveralChangeAtOnceIsAllChanged(t *testing.T) {
	h := start(t)
	id := h.added("Web", change{}).ID
	var wg sync.WaitGroup
	for _, to := range []change{
		{Name: new("Web servers")}, {Description: new("The front ends")}, {BootEntryID: new(&h.debian.ID)}, {Cmdline: new("quiet")},
		{Variables: &texts{"packages": "nginx"}}, {Paused: new(true)},
	} {
		wg.Go(func() {
			if _, err := h.Change(t.Context(), id, to); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	got := check.Must[*groups.Group](t)(h.Get(t.Context(), id))
	check.Equal(t, "all of it", []any{got.Name, got.Description, got.BootEntry.Name, got.Cmdline, got.Variables, got.Paused},
		[]any{"Web servers", "The front ends", "Debian 13", "quiet", texts{"packages": "nginx"}, true})
}

func TestAFaultOfTheDatabaseIsSaidAndLeavesNothingHalfDone(t *testing.T) {
	h := start(t)
	faults := testsupport.FaultsIn(t, h.db)
	var web *groups.Group
	faults.Each(t, func() (err error) {
		web, err = h.Add(t.Context(), change{Name: new("Web servers"), BootEntryID: new(&h.debian.ID), TemplateID: new(h.debian.TemplateID)})
		return err
	})
	web01 := h.machine("web01", web, nil)
	faults.Each(t, func() error {
		_, err := h.List(t.Context())
		return err
	})
	faults.Each(t, func() error {
		_, err := h.Change(t.Context(), web.ID, change{Name: new("Web")})
		return err
	})
	faults.Each(t, func() error {
		_, _, err := h.Install(t.Context(), web.ID)
		return err
	})
	faults.Each(t, func() error { return h.OwnDisk(t.Context(), web.ID) })
	check.OK(t, h.db.Delete(web01).Error)
	faults.Each(t, func() error { return h.Delete(t.Context(), web.ID) })

	_, err := h.Get(t.Context(), web.ID)
	check.Code(t, err, apierr.CodeNotFound)
	_, err = h.Change(t.Context(), web.ID, change{})
	check.Code(t, err, apierr.CodeNotFound)
	_, _, err = h.Install(t.Context(), web.ID)
	check.Code(t, err, apierr.CodeNotFound)
	check.Code(t, h.OwnDisk(t.Context(), web.ID), apierr.CodeNotFound)
	check.Code(t, h.Delete(t.Context(), web.ID), apierr.CodeNotFound)
}

func TestWhatIsDoneToAGroupIsLogged(t *testing.T) {
	h := start(t)
	web := h.added("Web", change{BootEntryID: new(&h.debian.ID)})
	_, err := h.Add(t.Context(), change{Name: new("web")})
	check.Field(t, err, "name", "already") // Of what is refused, nothing is said.
	h.changed(web.ID, change{Name: new("Web servers")})
	web01 := h.machine("web01", web, nil)
	_, _, err = h.Install(t.Context(), web.ID)
	check.OK(t, err)
	check.OK(t, h.db.Delete(web01).Error)
	check.OK(t, h.Delete(t.Context(), web.ID))
	var said []string
	lines, _ := h.log.Lines(logbook.Look{Limit: 10})
	for _, line := range lines {
		said = append(said, line.Message+" "+line.Details)
	}
	check.Equal(t, "the log, the last line first", said, []string{
		`a group was deleted group="Web servers"`, "machines were asked to boot what they are set to machines=web01",
		`a group was changed group="Web servers"`, "a group was added group=Web",
	})
}
