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

package history_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"gorm.io/gorm"

	"github.com/gonetboot/netboot/db"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/history"
	"github.com/gonetboot/netboot/services/states"
	"github.com/gonetboot/netboot/testsupport"
	"github.com/gonetboot/netboot/testsupport/check"
	"github.com/gonetboot/netboot/testsupport/seed"
)

func reader(gdb *gorm.DB) *history.Service { return history.New(gdb, states.New(gdb)) }

// happened writes something down as if it had happened a while ago.
func happened(t *testing.T, gdb *gorm.DB, kind models.EventKind, machine *models.Machine) uint64 {
	t.Helper()
	event := models.Event{At: db.Now(), Kind: kind, MAC: "9c:6b:00:1e:42:a7"}
	if machine != nil {
		event.MachineID, event.MAC = &machine.ID, ""
	}
	check.OK(t, gdb.Create(&event).Error)
	return event.ID
}

func idsOf(events []history.Event) []uint64 {
	ids := []uint64{}
	for _, event := range events {
		ids = append(ids, event.ID)
	}
	return ids
}

func TestWhatHappenedIsReadInPartsFromTheNewestBack(t *testing.T) {
	t.Parallel()
	gdb := testsupport.OpenDB(t)
	web01 := seed.Machine(t, gdb, "web01")
	var ids []uint64
	for range 6 {
		ids = append(ids, happened(t, gdb, models.EventBooted, web01))
	}
	slices.Reverse(ids)

	some, more, err := reader(gdb).Read(t.Context(), history.Look{Limit: 4})
	check.OK(t, err)
	check.Equal(t, "the last of it", idsOf(some), ids[:4])
	check.True(t, "there is more", more)

	happened(t, gdb, models.EventBooted, web01)
	some, more, err = reader(gdb).Read(t.Context(), history.Look{Limit: 2, Before: some[3].ID})
	check.OK(t, err)
	check.Equal(t, "what comes before that, whatever happens meanwhile", idsOf(some), ids[4:])
	check.True(t, "that was all", !more)
}

func TestWhatIsReadCanBeOfSomeMachinesAndOfSomeKinds(t *testing.T) {
	t.Parallel()
	gdb := testsupport.OpenDB(t)
	web := seed.Group(t, gdb, "Web servers")
	in := func(m *models.Machine) { m.GroupID = &web.ID }
	web01, web02, web03 := seed.Machine(t, gdb, "web01", in), seed.Machine(t, gdb, "web02", in), seed.Machine(t, gdb, "web03", in)
	db01 := seed.Machine(t, gdb, "db01")

	// The first of the group stops early on, and the second does most of what happens.
	everybody := []*models.Machine{web01, web02, db01, web02, nil, web02, db01}
	kinds := []models.EventKind{models.EventBooted, models.EventStarted, models.EventBooted, models.EventFinished, models.EventBooted}
	type wrote struct {
		id, machine uint64
		kind        models.EventKind
	}
	var all []wrote
	for i := range 40 {
		one, kind := everybody[i%len(everybody)], kinds[i%len(kinds)]
		if one == web01 && i > 15 {
			one = web02
		}
		if one == nil {
			kind = models.EventStranger
		}
		event := wrote{id: happened(t, gdb, kind, one), kind: kind}
		if one != nil {
			event.machine = one.ID
		}
		all = append([]wrote{event}, all...)
	}

	installs := []models.EventKind{models.EventStarted, models.EventFinished, models.EventStarted} // one of them twice
	for _, look := range []history.Look{
		{}, {Kinds: installs}, {Kinds: []models.EventKind{models.EventStranger}}, {Kinds: []models.EventKind{models.EventAdded}},
		{MachineID: web01.ID}, {MachineID: web03.ID}, {MachineID: db01.ID, Kinds: installs}, {MachineID: 4040404},
		{GroupID: web.ID}, {GroupID: web.ID, Kinds: installs}, {GroupID: web.ID, Kinds: []models.EventKind{models.EventStopped}}, {GroupID: 4040404},
		{GroupID: web.ID, MachineID: web01.ID}, {GroupID: web.ID, MachineID: db01.ID},
	} {
		for _, look.Before = range []uint64{0, all[11].id, all[len(all)-1].id} {
			for _, look.Limit = range []int{1, 3, 100} {
				want := []uint64{}
				for _, event := range all {
					if (look.MachineID == 0 || event.machine == look.MachineID) &&
						(look.GroupID == 0 || look.GroupID == web.ID && slices.Contains([]uint64{web01.ID, web02.ID, web03.ID}, event.machine)) &&
						(len(look.Kinds) == 0 || slices.Contains(look.Kinds, event.kind)) &&
						(look.Before == 0 || event.id < look.Before) {
						want = append(want, event.id)
					}
				}
				got, more, err := reader(gdb).Read(t.Context(), look)
				check.OK(t, err)
				what := fmt.Sprintf("%+v", look)
				check.Equal(t, what, idsOf(got), want[:min(len(want), look.Limit)])
				check.Equal(t, "whether there is more of "+what, more, len(want) > look.Limit)
			}
		}
	}
}

func TestWhatHappenedComesWithTheMachineAsItIsNow(t *testing.T) {
	t.Parallel()
	gdb := testsupport.OpenDB(t)
	debian := seed.Entry(t, gdb, "Debian 13", func(e *models.BootEntry) { e.Icon = "debian" })
	web01 := seed.Machine(t, gdb, "web1", func(m *models.Machine) { m.BootEntryID = &debian.ID })
	happened(t, gdb, models.EventAdded, web01)
	happened(t, gdb, models.EventStranger, nil)
	check.OK(t, gdb.Model(web01).Update("name", "web01").Error)
	seed.Install(t, gdb, web01, debian)

	events, _, err := reader(gdb).Read(t.Context(), history.Look{Limit: 10})
	check.OK(t, err)
	check.Equal(t, "how many", len(events), 2)
	check.True(t, "nobody has added the one", events[0].Machine == nil)
	check.Equal(t, "so there is only its MAC", events[0].MAC, models.MAC("9c:6b:00:1e:42:a7"))
	is := events[1].Machine
	check.Equal(t, "the other", []any{is.ID, is.Name, is.Icon, is.State}, []any{web01.ID, "web01", "debian", states.Booting})

	web02 := seed.Machine(t, gdb, "web02", seed.On("eno1", "9c:6b:00:1e:42:a7", "10.20.0.22"))
	events, _, err = reader(gdb).Read(t.Context(), history.Look{Limit: 10})
	check.OK(t, err)
	check.Equal(t, "which one it was, once somebody has added it", events[0].Machine.ID, web02.ID)
}

func TestReadingWhatHappenedSaysWhenItCannot(t *testing.T) {
	t.Parallel()
	gdb := testsupport.OpenDB(t)
	web := seed.Group(t, gdb, "Web servers")
	happened(t, gdb, models.EventBooted, seed.Machine(t, gdb, "web01", func(m *models.Machine) { m.GroupID = &web.ID }))

	testsupport.FaultsIn(t, gdb).Each(t, func() error {
		_, _, err := reader(gdb).Read(t.Context(), history.Look{GroupID: web.ID, Limit: 5})
		return err
	})
	happened(t, gdb, models.EventStranger, nil)
	testsupport.FaultsIn(t, gdb).Each(t, func() error {
		_, _, err := reader(gdb).Read(t.Context(), history.Look{Limit: 5})
		return err
	})
}

// A table of a million rows is read as quickly as one of ten when an index has what is wanted
// one after another. SQLite says whether one does, and has the same indexes as the others.
func TestAnIndexHasInOrderWhateverIsLookedFor(t *testing.T) {
	t.Parallel()
	gdb := testsupport.OpenDB(t)
	if gdb.Name() != db.SQLite {
		t.Skip("every engine says in another way how it finds something")
	}
	web := seed.Group(t, gdb, "Web servers")
	web01 := seed.Machine(t, gdb, "web01", func(m *models.Machine) { m.GroupID = &web.ID })
	happened(t, gdb, models.EventStopped, web01)

	type query struct {
		text string
		with []any
	}
	var asked []query
	note := func(tx *gorm.DB) {
		if text := tx.Statement.SQL.String(); !tx.DryRun && strings.HasPrefix(text, "SELECT") && strings.Contains(text, "`events`") {
			asked = append(asked, query{text, tx.Statement.Vars})
		}
	}
	check.OK(t, gdb.Callback().Query().After("*").Register("test:note", note))
	check.OK(t, gdb.Callback().Row().After("*").Register("test:note", note))

	kinds := []models.EventKind{models.EventStopped, models.EventStarted}
	for _, of := range []struct {
		look history.Look
		by   string
	}{
		{history.Look{}, "PRIMARY KEY (rowid"},
		{history.Look{Kinds: kinds}, "idx_events_kind (kind=? AND id"},
		{history.Look{MachineID: web01.ID}, "idx_events_machine_id (machine_id=? AND id"},
		{history.Look{GroupID: web.ID}, "idx_events_machine_id (machine_id=? AND id"},
		{history.Look{MachineID: web01.ID, Kinds: kinds}, "idx_events_machine_id_kind (machine_id=? AND kind=? AND id"},
		{history.Look{GroupID: web.ID, Kinds: kinds}, "idx_events_machine_id_kind (machine_id=? AND kind=? AND id"},
	} {
		asked = nil
		of.look.Before, of.look.Limit = 4040404, 5
		_, _, err := reader(gdb).Read(t.Context(), of.look)
		check.OK(t, err)
		check.True(t, "something was asked for", len(asked) > 0)
		for _, one := range asked {
			var steps []struct{ Detail string }
			check.OK(t, gdb.Raw("EXPLAIN QUERY PLAN "+one.text, one.with...).Scan(&steps).Error)
			for _, step := range steps {
				check.Lacks(t, step.Detail, "TEMP B-TREE") // to put them in order
				if strings.Contains(step.Detail, " events") {
					check.Contains(t, step.Detail, of.by)
				}
			}
		}
	}
}
