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

package states_test

import (
	"slices"
	"testing"
	"time"

	"github.com/gonetboot/netboot/db"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/states"
	"github.com/gonetboot/netboot/services/variables"
	"github.com/gonetboot/netboot/testsupport"
	"github.com/gonetboot/netboot/testsupport/check"
	"github.com/gonetboot/netboot/testsupport/seed"
)

type machine = models.Machine

func ago(d time.Duration) time.Time { return db.Now().Add(-d) }

func TestHowMachinesAreDoing(t *testing.T) {
	t.Parallel()
	gdb := testsupport.OpenDB(t)
	answers, own := seed.Template(t, gdb, "debian-preseed"), seed.Template(t, gdb, "web-preseed")
	kickstart := seed.Template(t, gdb, "rhel-kickstart", func(f *models.Template) { f.Format = models.FormatKickstart })
	debian := seed.Entry(t, gdb, "Debian 13", func(e *models.BootEntry) { e.Icon, e.TemplateID = "debian", &answers.ID })
	rescue := seed.Entry(t, gdb, "Rescue shell", func(e *models.BootEntry) { e.Kernel = "" })
	web := seed.Group(t, gdb, "Web servers", func(g *models.Group) { g.BootEntryID = &debian.ID })
	paused := seed.Group(t, gdb, "Storage", func(g *models.Group) { g.BootEntryID, g.Paused = &debian.ID, true })
	inWeb := func(m *machine) { m.GroupID = &web.ID }
	next := func(m *machine) { m.NextBoot = models.BootSystem }
	ended := func(outcome models.Outcome, at time.Time) func(*models.Install) {
		return func(i *models.Install) {
			i.StartedAt, i.EndedAt, i.Outcome, i.Reason = at.Add(-7*time.Minute), &at, outcome, "It found no disk."
		}
	}
	began := func(since time.Duration, answered bool) func(*models.Install) {
		return func(i *models.Install) {
			i.StartedAt = ago(since)
			if answered {
				i.AnsweredAt = &i.StartedAt
			}
		}
	}

	seed.Machine(t, gdb, "nothing", next)
	seed.Machine(t, gdb, "own disk", inWeb)
	seed.Machine(t, gdb, "ready", inWeb, next)
	seed.Machine(t, gdb, "of a paused group", next, func(m *machine) { m.GroupID = &paused.ID })
	seed.Machine(t, gdb, "cannot", inWeb, next, func(m *machine) { m.BootEntryID = &rescue.ID })
	arm := seed.Entry(t, gdb, "Windows for Arm", func(e *models.BootEntry) {
		e.Method, e.Arch, e.Files = models.MethodWindows, models.ArchAArch64, map[string]string{"bcd": "/w/bcd", "boot.sdi": "/w/boot.sdi", "boot.wim": "/w/boot.wim"}
	})
	seed.Machine(t, gdb, "without a BIOS", next, func(m *machine) { m.BootEntryID = &arm.ID })
	seed.Machine(t, gdb, "cannot, and need not", func(m *machine) { m.BootEntryID = &rescue.ID })
	seed.Machine(t, gdb, "answered by its own", inWeb, next, func(m *machine) { m.TemplateID = &own.ID })
	seed.Machine(t, gdb, "cannot read it", inWeb, next, func(m *machine) { m.TemplateID = &kickstart.ID })
	seed.Machine(t, gdb, "cannot read it, and need not", inWeb, func(m *machine) { m.TemplateID = &kickstart.ID })
	seed.Install(t, gdb, seed.Machine(t, gdb, "installed", inWeb), debian, ended(models.OutcomeFinished, ago(time.Hour)))
	seed.Install(t, gdb, seed.Machine(t, gdb, "set to something else", func(m *machine) { m.BootEntryID = &rescue.ID }), debian,
		ended(models.OutcomeFinished, ago(time.Hour)))
	seed.Install(t, gdb, seed.Machine(t, gdb, "booting", inWeb, next), debian, began(0, false))
	seed.Install(t, gdb, seed.Machine(t, gdb, "loading a lot", inWeb, next), debian, began(14*time.Minute, false))
	seed.Install(t, gdb, seed.Machine(t, gdb, "never asked", inWeb, next), debian, began(16*time.Minute, false))
	seed.Install(t, gdb, seed.Machine(t, gdb, "installing", inWeb, next), debian, began(4*time.Minute-time.Second, true))
	seed.Install(t, gdb, seed.Machine(t, gdb, "taking long", inWeb, next), debian, began(time.Hour, true))
	seed.Install(t, gdb, seed.Machine(t, gdb, "silent", inWeb, next), debian, began(3*time.Hour, true))
	stopped := seed.Machine(t, gdb, "stopped", inWeb)
	seed.Install(t, gdb, stopped, debian, ended(models.OutcomeFinished, ago(48*time.Hour)))
	seed.Install(t, gdb, stopped, debian, ended(models.OutcomeStopped, ago(time.Minute)))
	again := seed.Machine(t, gdb, "asked again", inWeb, next)
	seed.Install(t, gdb, again, debian, ended(models.OutcomeReplaced, ago(time.Minute)))

	fleet := check.Must[*states.Fleet](t)(states.New(gdb).All(t.Context()))
	is := map[string]states.Machine{}
	for _, m := range fleet.Machines {
		is[m.Name] = m
	}
	for name, want := range map[string]states.State{
		"nothing": states.Nothing, "own disk": states.OwnDisk, "ready": states.Ready, "without a BIOS": states.Ready, "of a paused group": states.OwnDisk,
		"cannot": states.CannotBoot, "cannot, and need not": states.OwnDisk, "installed": states.Installed,
		"set to something else": states.Installed, "booting": states.Booting, "installing": states.Installing, "taking long": states.Installing, "silent": states.Silent, "stopped": states.Stopped,
		"loading a lot": states.Booting, "never asked": states.Silent,
		"asked again": states.Ready, "answered by its own": states.Ready, "cannot read it": states.CannotBoot, "cannot read it, and need not": states.OwnDisk,
	} {
		check.Equal(t, name, is[name].State, want)
		check.Equal(t, name+" needs somebody", want.NeedsSomebody(), slices.Contains([]string{"cannot", "cannot read it", "never asked", "silent", "stopped"}, name))
	}

	left := func(name string) int {
		if is[name].MinutesLeft == nil {
			return 0
		}
		return *is[name].MinutesLeft
	}
	check.Equal(t, "minutes left of 7", []int{left("booting"), left("installing"), left("taking long"), left("silent")}, []int{7, 4, 0, 0})
	check.Equal(t, "how full", []int{is["booting"].Percent, is["installing"].Percent, is["taking long"].Percent}, []int{1, 54, 96})
	check.Equal(t, "why it cannot", is["cannot"].Lacks, []string{"kernel"})
	check.Equal(t, "what the others lack, which is a list too", is["ready"].Lacks, []string{})
	check.Equal(t, "why it stopped", is["stopped"].Reason, "It found no disk.")
	check.Equal(t, "what the silent ones have not done", []string{is["never asked"].Reason, is["silent"].Reason, is["loading a lot"].Reason},
		[]string{"It has not asked for its answer file.", "", ""})
	check.True(t, "since when it has stopped", time.Since(*is["stopped"].At) < 2*time.Minute)
	check.True(t, "when it was last installed", time.Since(*is["stopped"].InstalledAt) > 47*time.Hour && is["ready"].InstalledAt == nil)
	check.Equal(t, "what it boots by its group", []any{is["ready"].System, is["ready"].Icon, is["ready"].Installs}, []any{"Debian 13", "debian", true})
	check.Equal(t, "and by itself", []any{is["cannot"].System, *is["cannot"].BootEntryID, is["cannot"].Installs}, []any{"Rescue shell", rescue.ID, false})
	check.Equal(t, "what answers its installer", *is["ready"].Template, states.Template{ID: answers.ID, Name: "debian-preseed", Format: models.FormatPreseed, From: variables.FromBootEntry})
	check.Equal(t, "or its own", *is["answered by its own"].Template, states.Template{ID: own.ID, Name: "web-preseed", Format: models.FormatPreseed, From: variables.FromMachine})
	check.True(t, "and nothing where there is none", is["cannot"].Template == nil && is["nothing"].Template == nil)
	const wrong = "rhel-kickstart is a Kickstart file, and Debian 13 reads a preseed file."
	for name, reason := range map[string]string{"cannot read it": wrong, "cannot read it, and need not": ""} {
		check.Equal(t, name+", and why", []string{is[name].Reason, is[name].Template.Wrong}, []string{reason, wrong})
	}

	check.Equal(t, "what is on it, and what it boots now", []string{is["set to something else"].LastInstall, is["set to something else"].System},
		[]string{"Debian 13", "Rescue shell"})
	check.Equal(t, "what was installed on one where nothing was", is["ready"].LastInstall, "")

	takes, known := fleet.Usual(debian.ID)
	check.True(t, "how long Debian takes", known && takes == 7*time.Minute)
	check.Equal(t, "which goes for whoever boots it", *is["ready"].UsualMinutes, 7)
	check.True(t, "and for nobody who boots something else, or nothing", is["cannot"].UsualMinutes == nil && is["nothing"].UsualMinutes == nil)
	_, known = fleet.Usual(rescue.ID)
	check.True(t, "nobody knows how long the other one takes", !known)
	check.Equal(t, "those of a group", len(fleet.Of(func(m *states.Machine) bool { return m.GroupID != nil && *m.GroupID == web.ID })), 15)
}

func TestTheFirstInstallOfASystemFillsWithoutATime(t *testing.T) {
	t.Parallel()
	gdb := testsupport.OpenDB(t)
	entry := seed.Entry(t, gdb, "Debian 13")
	for name, since := range map[string]time.Duration{"a": time.Minute, "b": 10 * time.Minute, "c": 100 * time.Minute} {
		seed.Install(t, gdb, seed.Machine(t, gdb, name), entry, func(i *models.Install) { i.StartedAt = ago(since) })
	}
	// One whose boot entry is gone has nothing to go by either.
	check.OK(t, gdb.Model(&models.Install{}).Where("system_name = ? AND machine_id = ?", entry.Name, 1).Update("boot_entry_id", nil).Error)
	fleet := check.Must[*states.Fleet](t)(states.New(gdb).All(t.Context()))
	before := 0
	for _, m := range fleet.Machines {
		check.True(t, m.Name+" has come further than the one before, and nobody knows how far", m.Percent > before && m.Percent < 96 && m.MinutesLeft == nil)
		before = m.Percent
	}
}

func TestOneSlowInstallDoesNotCountForMuch(t *testing.T) {
	t.Parallel()
	gdb := testsupport.OpenDB(t)
	entry, web01 := seed.Entry(t, gdb, "Debian 13"), seed.Machine(t, gdb, "web01")
	// What was so long ago counts for nothing, as there have been enough since.
	for i, minutes := range []int{90, 90, 90, 6, 7, 8, 7, 95, 7, 6, 8, 7, 7} {
		began := ago(time.Duration(48-i) * time.Hour)
		ended := began.Add(time.Duration(minutes) * time.Minute)
		seed.Install(t, gdb, web01, entry, func(i *models.Install) {
			i.StartedAt, i.EndedAt, i.Outcome = began, &ended, models.OutcomeFinished
		})
	}
	usual, _ := check.Must[*states.Fleet](t)(states.New(gdb).All(t.Context())).Usual(entry.ID)
	check.Equal(t, "how long it usually takes", usual, 7*time.Minute)
}

func TestAFaultOfTheDatabaseIsSaid(t *testing.T) {
	t.Parallel()
	gdb := testsupport.OpenDB(t)
	service := states.New(gdb)
	testsupport.FaultsIn(t, gdb).Each(t, func() error {
		_, err := service.All(t.Context())
		return err
	})
}
