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

// Package overview is all of it at a glance: how many there are of everything, which machines
// install now, which of them need somebody, and who is in which group.
package overview

import (
	"cmp"
	"context"
	"math"
	"slices"
	"time"

	"gorm.io/gorm"

	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/groups"
	"github.com/gonetboot/netboot/services/media"
	"github.com/gonetboot/netboot/services/states"
	"github.com/gonetboot/netboot/services/strangers"
)

// Service sees to it.
type Service struct {
	db        *gorm.DB
	machines  *states.Service
	groups    *groups.Service
	strangers *strangers.Service
	media     *media.Service
}

// New makes one.
func New(gdb *gorm.DB, machines *states.Service, all *groups.Service, unknown *strangers.Service, systems *media.Service) *Service {
	return &Service{db: gdb, machines: machines, groups: all, strangers: unknown, media: systems}
}

// Counts is how many there are of everything that has a page.
type Counts struct {
	Machines    int64
	Groups      int64
	Networks    int64
	BootEntries int64
	Media       int64 // systems that machines can have
	Templates   int64
}

// Counts counts them.
func (s *Service) Counts(ctx context.Context) (*Counts, error) {
	var counts Counts
	for _, one := range []struct {
		of any
		n  *int64
	}{
		{&models.Machine{}, &counts.Machines},
		{&models.Group{}, &counts.Groups},
		{&models.Network{}, &counts.Networks},
		{&models.BootEntry{}, &counts.BootEntries},
		{&models.Template{}, &counts.Templates},
	} {
		if err := s.db.WithContext(ctx).Model(one.of).Count(one.n).Error; err != nil {
			return nil, err
		}
	}
	systems, err := s.media.Count(ctx)
	counts.Media = int64(systems)
	return &counts, err
}

// Bootloaders is how many of them a machine may be sent first of all, and how many of those
// are missing. What only starts Windows is not among them, for no other machine misses it.
func (s *Service) Bootloaders() (all, missing int) {
	for _, one := range s.media.Store.Bootloaders() {
		if one.Windows {
			continue
		}
		if all++; !one.Here {
			missing++
		}
	}
	return all, missing
}

// Figures is what a monitoring system is told of the machines.
type Figures struct {
	States    map[states.State]int // how many are in each state there is
	Strangers int                  // how many asked to boot that nobody has added
	Installs  map[models.Outcome]int
}

// Figures counts them. Installs are kept for good, so those that ended only ever get more.
func (s *Service) Figures(ctx context.Context) (*Figures, error) {
	fleet, err := s.machines.All(ctx)
	if err != nil {
		return nil, err
	}
	f := &Figures{States: map[states.State]int{}, Installs: map[models.Outcome]int{}}
	for _, state := range states.States {
		f.States[state] = 0
	}
	for i := range fleet.Machines {
		f.States[fleet.Machines[i].State]++
	}

	tx := s.db.WithContext(ctx)
	for _, outcome := range []models.Outcome{models.OutcomeFinished, models.OutcomeStopped} {
		var n int64
		if err := tx.Model(&models.Install{}).Where("outcome = ?", outcome).Count(&n).Error; err != nil {
			return nil, err
		}
		f.Installs[outcome] = int(n)
	}
	var strangers int64
	if err := tx.Model(&models.Stranger{}).Count(&strangers).Error; err != nil {
		return nil, err
	}
	f.Strangers = int(strangers)
	return f, nil
}

// Shown is how many machines there is room for in a tile of the page, which is asked for every
// few seconds. Where there are more, the last place is for saying how many.
const Shown = 12

// Some is the first of so many machines.
type Some struct {
	Count    int
	Machines []states.Machine
}

func first(all []states.Machine) Some {
	some := Some{Count: len(all), Machines: all}
	if len(all) > Shown {
		some.Machines = all[:Shown-1]
	}
	return some
}

// withNeeding is the first of them too, but nobody who needs somebody is left out for one who
// does not. They stay in their order, so that each is where it was.
func withNeeding(all []states.Machine) Some {
	if len(all) <= Shown {
		return first(all)
	}
	others := Shown - 1
	for i := range all {
		if all[i].State.NeedsSomebody() {
			others--
		}
	}
	some := make([]states.Machine, 0, len(all))
	for i := range all {
		needs := all[i].State.NeedsSomebody()
		if !needs {
			others--
		}
		if needs || others >= 0 {
			some = append(some, all[i])
		}
	}
	return Some{Count: len(all), Machines: some[:Shown-1]}
}

// Group is one of them with its machines.
type Group struct {
	models.Group
	Some
	Installed int // how many of all its machines are
}

// Overview is all of it.
type Overview struct {
	Machines int

	Installing Some // the next to be done first
	Needing    Some // somebody to look after them, the last to do so first
	Groups     []Group
	Alone      Some // in no group

	// Last is the machine that was done installing last, if any was.
	Last *states.Machine

	// Strangers is the machines that asked to boot and that nobody has added.
	Strangers []models.Stranger

	// Begun is whether a machine has booted from here already. Until one has, CanBoot says
	// whether there is anything that one could.
	Begun   bool
	CanBoot bool
}

// Overview puts it together.
func (s *Service) Overview(ctx context.Context) (*Overview, error) {
	fleet, err := s.machines.All(ctx)
	if err != nil {
		return nil, err
	}
	o := &Overview{
		Machines:   len(fleet.Machines),
		Installing: first(sorted(fleet.Of(installs), nextToBeDone)),
		Needing:    first(sorted(fleet.Of(func(m *states.Machine) bool { return m.State.NeedsSomebody() }), lastToStop)),
		Alone:      withNeeding(fleet.Of(func(m *states.Machine) bool { return m.GroupID == nil })),
		Last:       last(fleet.Machines),
	}
	all, err := s.groups.Of(ctx, fleet)
	if err != nil {
		return nil, err
	}
	o.Groups = make([]Group, len(all))
	for i, group := range all {
		o.Groups[i] = Group{Group: group.Group, Some: withNeeding(group.Machines), Installed: installed(group.Machines)}
	}
	if o.Strangers, err = s.strangers.All(ctx); err != nil {
		return nil, err
	}
	return o, s.begin(ctx, o)
}

// begin says how far whoever set this server up has come.
func (s *Service) begin(ctx context.Context, o *Overview) error {
	tx := s.db.WithContext(ctx)
	var booted int64
	if err := tx.Model(&models.Machine{}).Where("last_boot_at IS NOT NULL").Count(&booted).Error; err != nil {
		return err
	}
	if o.Begun = booted > 0; o.Begun {
		return nil
	}
	var entries []models.BootEntry
	if err := tx.Find(&entries).Error; err != nil {
		return err
	}
	o.CanBoot = slices.ContainsFunc(entries, func(e models.BootEntry) bool { return e.Lacks() == nil })
	return nil
}

func installs(m *states.Machine) bool {
	return m.State == states.Booting || m.State == states.Installing
}

func installed(all []states.Machine) int {
	n := 0
	for i := range all {
		if all[i].State == states.Installed {
			n++
		}
	}
	return n
}

// last is the one that was installed last.
func last(all []states.Machine) *states.Machine {
	var last *states.Machine
	for i := range all {
		if at := all[i].InstalledAt; at != nil && (last == nil || last.InstalledAt.Before(*at)) {
			last = &all[i]
		}
	}
	return last
}

func sorted(all []states.Machine, by func(a, b states.Machine) int) []states.Machine {
	slices.SortStableFunc(all, by)
	return all
}

// nextToBeDone goes by the time that each has left, and by how far it has come where nobody
// knows that.
func nextToBeDone(a, b states.Machine) int {
	left := func(m states.Machine) int {
		if m.MinutesLeft == nil {
			return math.MaxInt
		}
		return *m.MinutesLeft
	}
	return cmp.Or(cmp.Compare(left(a), left(b)), cmp.Compare(b.Percent, a.Percent))
}

// lastToStop goes by when something was last heard. Of one that never began that is never.
func lastToStop(a, b states.Machine) int {
	var never time.Time
	return cmp.Or(b.At, &never).Compare(*cmp.Or(a.At, &never))
}
