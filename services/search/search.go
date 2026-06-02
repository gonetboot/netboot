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

// Package search finds what somebody remembers a part of: a machine by its name, its MAC or
// its address, and everything else by its name.
package search

import (
	"cmp"
	"context"
	"slices"

	"gorm.io/gorm"

	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/names"
	"github.com/gonetboot/netboot/services/states"
	"github.com/gonetboot/netboot/services/templates"
)

// shown is how many of a kind are told. Whoever sees more than these writes on instead.
const shown = 5

// Service looks for things.
type Service struct {
	db        *gorm.DB
	machines  *states.Service
	templates *templates.Service
}

// New makes one.
func New(gdb *gorm.DB, machines *states.Service, answers *templates.Service) *Service {
	return &Service{db: gdb, machines: machines, templates: answers}
}

// Found is what was found of one kind.
type Found[T any] struct {
	First []T // those that fit best
	Count int // of all of them
}

// Everything is what was found of every kind.
type Everything struct {
	Machines    Found[Machine]
	Groups      Found[Group]
	Networks    Found[models.Network]
	BootEntries Found[models.BootEntry]
	Templates   Found[Template]
	Snippets    Found[models.Snippet]
}

// Machine is one that was found.
type Machine struct {
	states.Machine
	// MAC is the one that it was found by, if it was, and Address that of the same card, or of
	// the one that it boots over.
	MAC     models.MAC
	Address string
}

// Group is one that was found, and who is in it.
type Group struct {
	models.Group
	Machines []states.Machine
}

// Template is one that was found, and whose installer reads it.
type Template struct {
	models.Template
	System string
}

// For finds what has this text in it.
func (s *Service) For(ctx context.Context, text string) (*Everything, error) {
	want := read(text)
	found := &Everything{}
	if want.text == "" {
		return found, nil
	}
	fleet, err := s.machines.All(ctx)
	if err != nil {
		return nil, err
	}
	tx := s.db.WithContext(ctx)
	if found.Machines, err = machinesOf(tx, want, fleet.Machines); err != nil {
		return nil, err
	}

	groups, err := of(tx.Select("id", "name", "description"), func(g *models.Group) (string, int) { return g.Name, want.fits(g.Name, g.Description) })
	if err != nil {
		return nil, err
	}
	found.Groups = with(groups, func(g models.Group) Group {
		return Group{Group: g, Machines: fleet.Of(func(m *states.Machine) bool { return m.GroupID != nil && *m.GroupID == g.ID })}
	})

	if found.Networks, err = of(tx.Select("id", "name", "subnet"), func(n *models.Network) (string, int) { return n.Name, want.fitsNetwork(n) }); err != nil {
		return nil, err
	}
	if found.BootEntries, err = of(tx.Select("id", "name", "slug", "icon", "method"), func(e *models.BootEntry) (string, int) { return e.Name, want.fits(e.Name, e.Slug) }); err != nil {
		return nil, err
	}
	files, err := of(tx.Select("id", "name", "format", "starter"), func(t *models.Template) (string, int) { return t.Name, want.fits(t.Name) })
	if err != nil {
		return nil, err
	}
	systems, err := s.templates.Systems(ctx, files.First)
	if err != nil {
		return nil, err
	}
	found.Templates = with(files, func(t models.Template) Template { return Template{Template: t, System: systems[t.ID]} })
	found.Snippets, err = of(tx.Select("id", "name", "format"), func(p *models.Snippet) (string, int) { return p.Name, want.fits(p.Name) })
	return found, err
}

// of reads all there is of a kind, and finds what fits. That is as quick as having the database
// look, for nobody has very many, and it is the same on every engine for every alphabet.
func of[T any](tx *gorm.DB, how func(*T) (name string, fits int)) (Found[T], error) {
	var all []T
	if err := tx.Find(&all).Error; err != nil {
		return Found[T]{}, err
	}
	return best(all, how), nil
}

// best is what fits, in the order of how well it does and then by name.
func best[T any](all []T, how func(*T) (name string, fits int)) Found[T] {
	type hit struct {
		at   int
		name string
		fits int
	}
	var hits []hit
	for i := range all {
		if name, fits := how(&all[i]); fits != not {
			hits = append(hits, hit{i, name, fits})
		}
	}
	slices.SortFunc(hits, func(a, b hit) int {
		return cmp.Or(cmp.Compare(a.fits, b.fits), names.Compare(a.name, b.name))
	})
	found := Found[T]{Count: len(hits), First: make([]T, min(len(hits), shown))}
	for i := range found.First {
		found.First[i] = all[hits[i].at]
	}
	return found
}

// with has more to say of each that was found.
func with[From, To any](found Found[From], more func(From) To) Found[To] {
	all := Found[To]{Count: found.Count, First: make([]To, len(found.First))}
	for i, one := range found.First {
		all.First[i] = more(one)
	}
	return all
}

func machinesOf(tx *gorm.DB, want wanted, fleet []states.Machine) (Found[Machine], error) {
	var cards []models.Interface
	if err := tx.Select("machine_id", "mac", "address", "ipv6_address", "is_primary").Order("is_primary DESC, id").Find(&cards).Error; err != nil {
		return Found[Machine]{}, err
	}
	has := make(map[uint64][]models.Interface, len(fleet))
	for _, card := range cards {
		has[card.MachineID] = append(has[card.MachineID], card)
	}

	type candidate struct {
		Machine
		fits int
	}
	all := make([]candidate, len(fleet))
	for i, machine := range fleet {
		one := candidate{Machine: Machine{Machine: machine}, fits: want.fits(machine.Name)}
		for j, card := range has[machine.ID] {
			fits, mac, address := want.fitsCard(&card)
			if fits >= one.fits {
				mac = "" // It was found by something better.
			}
			if j == 0 || fits < one.fits {
				one.MAC, one.Address = mac, address
			}
			one.fits = min(one.fits, fits)
		}
		all[i] = one
	}
	hits := best(all, func(c *candidate) (string, int) { return c.Name, c.fits })
	return with(hits, func(c candidate) Machine { return c.Machine }), nil
}
