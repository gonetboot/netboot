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

package overview_test

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/gonetboot/netboot/db"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/catalogue"
	"github.com/gonetboot/netboot/services/groups"
	"github.com/gonetboot/netboot/services/installs"
	"github.com/gonetboot/netboot/services/media"
	"github.com/gonetboot/netboot/services/overview"
	"github.com/gonetboot/netboot/services/states"
	"github.com/gonetboot/netboot/services/strangers"
	"github.com/gonetboot/netboot/testsupport"
	"github.com/gonetboot/netboot/testsupport/check"
	"github.com/gonetboot/netboot/testsupport/seed"
)

func start(t *testing.T, gdb *gorm.DB) *overview.Service {
	t.Helper()
	log, machines := testsupport.Logger(), states.New(gdb)
	systems := media.New(media.Deps{
		DB: gdb, Log: log, Machines: machines,
		Store: check.Must[*media.Store](t)(media.OpenStore(t.TempDir())), Catalogue: check.Must[*catalogue.Catalogue](t)(catalogue.Load(t.TempDir(), log)),
	})
	return overview.New(gdb, machines, groups.New(gdb, log, machines, installs.New(gdb, log)), strangers.New(gdb, log), systems)
}

func read(t *testing.T, gdb *gorm.DB) *overview.Overview {
	t.Helper()
	return check.Must[*overview.Overview](t)(start(t, gdb).Overview(t.Context()))
}

func namesOf(some overview.Some) []string {
	all := []string{}
	for _, machine := range some.Machines {
		all = append(all, machine.Name)
	}
	return all
}

// began is an install that goes on for so long already.
func began(ago time.Duration, answered bool) func(*models.Install) {
	return func(i *models.Install) {
		i.StartedAt = db.Now().Add(-ago)
		if answered {
			i.AnsweredAt = &i.StartedAt
		}
	}
}

// ended is one that took seven minutes.
func ended(ago time.Duration, outcome models.Outcome) func(*models.Install) {
	return func(i *models.Install) {
		at := db.Now().Add(-ago)
		i.StartedAt, i.EndedAt, i.Outcome = at.Add(-7*time.Minute), &at, outcome
	}
}

func TestWhatGoesOnAndWhoNeedsSomebody(t *testing.T) {
	t.Parallel()
	gdb := testsupport.OpenDB(t)
	debian, ubuntu := seed.Entry(t, gdb, "Debian 13"), seed.Entry(t, gdb, "Ubuntu 24.04")
	rescue := seed.Entry(t, gdb, "Rescue shell", func(e *models.BootEntry) { e.Kernel = "" })
	group := func(name string, entry *models.BootEntry) *models.Group {
		return seed.Group(t, gdb, name, func(g *models.Group) { g.BootEntryID = &entry.ID })
	}
	machine := func(in *models.Group, name string, install ...func(*models.Install)) {
		t.Helper()
		m := seed.Machine(t, gdb, name, func(m *models.Machine) { m.GroupID = &in.ID })
		for _, how := range install {
			seed.Install(t, gdb, m, &models.BootEntry{ID: *in.BootEntryID, Name: "?"}, how)
		}
	}
	web, k8s, storage := group("Web servers", debian), group("Kubernetes", ubuntu), group("Storage", debian)
	group("Hypervisors", debian)
	machine(web, "web01", ended(50*time.Minute, models.OutcomeFinished))
	machine(web, "web02", ended(40*time.Minute, models.OutcomeFinished))
	machine(web, "web03", began(3*time.Minute+time.Second, true))
	machine(web, "web04", began(5*time.Minute+time.Second, true))
	machine(k8s, "k8s01", began(time.Minute, false))
	machine(k8s, "k8s02", began(20*time.Minute, true)) // as nothing of its kind has ended, nobody knows when it will
	machine(storage, "ceph01", ended(60*time.Minute, models.OutcomeFinished))
	machine(storage, "ceph02", began(3*time.Hour, true))
	machine(storage, "ceph03", ended(90*time.Minute, models.OutcomeStopped))
	seed.Machine(t, gdb, "bench01", func(m *models.Machine) { m.BootEntryID, m.NextBoot = &rescue.ID, models.BootSystem })
	seed.Machine(t, gdb, "a kiosk")
	check.OK(t, strangers.New(gdb, testsupport.Logger()).Note(t.Context(), "9c:6b:00:1e:42:a7", seed.IP("10.20.0.151")))

	o := read(t, gdb)
	check.Equal(t, "how many there are", o.Machines, 11)
	check.Equal(t, "the next to be done", namesOf(o.Installing), []string{"web04", "web03", "k8s02", "k8s01"})
	check.Equal(t, "the last to stop, and those that never began", namesOf(o.Needing), []string{"ceph03", "ceph02", "bench01"})
	check.Equal(t, "those in no group", namesOf(o.Alone), []string{"a kiosk", "bench01"})
	check.Equal(t, "the last that was done", o.Last.Name, "web02")
	check.Equal(t, "who asked", []any{len(o.Strangers), o.Strangers[0].MAC}, []any{1, models.MAC("9c:6b:00:1e:42:a7")})

	var got []string
	for _, group := range o.Groups {
		got = append(got, fmt.Sprintf("%s: %d installed of %d, %v", group.Name, group.Installed, group.Count, namesOf(group.Some)))
	}
	check.Equal(t, "the groups", got, []string{
		"Storage: 1 installed of 3, [ceph01 ceph02 ceph03]",
		"Web servers: 2 installed of 4, [web01 web02 web03 web04]",
		"Kubernetes: 0 installed of 2, [k8s01 k8s02]",
		"Hypervisors: 0 installed of 0, []",
	})
	check.Equal(t, "what they boot", o.Groups[1].BootEntry.Name, "Debian 13")
}

func TestOfManyMachinesTheFirstAreTold(t *testing.T) {
	t.Parallel()
	gdb := testsupport.OpenDB(t)
	debian, rescue := seed.Entry(t, gdb, "Debian 13"), seed.Entry(t, gdb, "Rescue shell", func(e *models.BootEntry) { e.Kernel = "" })
	// group is one of so many machines, of which these need somebody.
	group := func(name string, count int, needing ...int) *models.Group {
		g := seed.Group(t, gdb, name, func(g *models.Group) { g.BootEntryID = &debian.ID })
		for i := range count {
			seed.Machine(t, gdb, fmt.Sprint(name, i+1), func(m *models.Machine) {
				m.GroupID = &g.ID
				if slices.Contains(needing, i+1) {
					m.BootEntryID, m.NextBoot = &rescue.ID, models.BootSystem
				}
			})
		}
		return g
	}
	group("few", 12, 5)
	group("more", 13, 2, 13)
	group("bad", 30, 1, 2, 3, 4, 6, 7, 8, 9, 10, 11, 12, 13, 14)
	for name, want := range map[string]struct {
		count int
		first []int
	}{
		"few":  {12, []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12}},
		"more": {13, []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 13}},
		"bad":  {30, []int{1, 2, 3, 4, 6, 7, 8, 9, 10, 11, 12}},
	} {
		names := make([]string, len(want.first))
		for i, n := range want.first {
			names[i] = fmt.Sprint(name, n)
		}
		all := read(t, gdb).Groups
		of := all[slices.IndexFunc(all, func(g overview.Group) bool { return g.Name == name })]
		check.Equal(t, name+": how many there are", of.Count, want.count)
		check.Equal(t, name+": the first of them", namesOf(of.Some), names)
	}
	check.Equal(t, "all that need somebody", len(read(t, gdb).Needing.Machines), overview.Shown-1)
}

func TestHowFarSomebodyHasCome(t *testing.T) {
	t.Parallel()
	gdb := testsupport.OpenDB(t)
	is := func() []bool {
		o := read(t, gdb)
		return []bool{o.CanBoot, o.Begun}
	}
	check.Equal(t, "with nothing here", is(), []bool{false, false})
	rescue := seed.Entry(t, gdb, "Rescue shell", func(e *models.BootEntry) { e.Kernel = "" })
	check.Equal(t, "with something that is not finished", is(), []bool{false, false})
	check.OK(t, gdb.Model(rescue).Update("kernel", "/media/rescue/vmlinuz").Error)
	check.Equal(t, "with something to boot", is(), []bool{true, false})
	web01 := seed.Machine(t, gdb, "web01")
	check.Equal(t, "with a machine that has not", is(), []bool{true, false})
	check.OK(t, gdb.Model(web01).Update("last_boot_at", db.Now()).Error)
	check.Equal(t, "once one has", is()[1], true)
}

func TestHowManyThereAre(t *testing.T) {
	t.Parallel()
	gdb := testsupport.OpenDB(t)
	for i := range 6 {
		name := fmt.Sprint("number ", i)
		seed.Machine(t, gdb, name)
		if i > 0 {
			seed.Group(t, gdb, name)
		}
		if i > 1 {
			seed.Network(t, gdb, name, fmt.Sprintf("10.20.%d.0/24", i))
		}
		if i > 2 {
			seed.Entry(t, gdb, name)
		}
		if i > 3 {
			seed.Template(t, gdb, name)
		}
	}
	counts := check.Must[*overview.Counts](t)(start(t, gdb).Counts(t.Context()))
	check.Equal(t, "of everything", *counts, overview.Counts{Machines: 6, Groups: 5, Networks: 4, BootEntries: 3, Templates: 2})
}

func TestTheFiguresForAMonitoringSystem(t *testing.T) {
	t.Parallel()
	gdb := testsupport.OpenDB(t)
	debian, web01, web02 := seed.Entry(t, gdb, "Debian 13"), seed.Machine(t, gdb, "web01"), seed.Machine(t, gdb, "web02")
	seed.Install(t, gdb, web01, debian, ended(time.Hour, models.OutcomeStopped))
	seed.Install(t, gdb, web01, debian, ended(time.Minute, models.OutcomeFinished))
	seed.Install(t, gdb, web02, debian, ended(time.Minute, models.OutcomeFinished))
	seed.Install(t, gdb, web02, debian, ended(time.Minute, models.OutcomeReplaced))
	seed.Install(t, gdb, web02, debian, began(time.Minute, true))
	check.OK(t, strangers.New(gdb, testsupport.Logger()).Note(t.Context(), "9c:6b:00:1e:42:a7", seed.IP("10.20.0.151")))

	got := check.Must[*overview.Figures](t)(start(t, gdb).Figures(t.Context()))
	check.Equal(t, "the machines, in every state there is", got.States, map[states.State]int{
		states.Nothing: 1, states.Ready: 0, states.CannotBoot: 0, states.Booting: 0, states.Installing: 1, states.Silent: 0,
		states.Stopped: 0, states.Installed: 0, states.OwnDisk: 0,
	})
	check.Equal(t, "how installs ended", got.Installs, map[models.Outcome]int{models.OutcomeFinished: 2, models.OutcomeStopped: 1})
	check.Equal(t, "who asked", got.Strangers, 1)
}

func TestAFaultOfTheDatabaseIsSaid(t *testing.T) {
	t.Parallel()
	gdb := testsupport.OpenDB(t)
	faults, service := testsupport.FaultsIn(t, gdb), start(t, gdb)
	faults.Each(t, func() error {
		_, err := service.Overview(t.Context())
		return err
	})
	faults.Each(t, func() error {
		_, err := service.Counts(t.Context())
		return err
	})
	faults.Each(t, func() error {
		_, err := service.Figures(t.Context())
		return err
	})
}
