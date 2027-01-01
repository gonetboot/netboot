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

// Package plan is what a machine gets: what it boots, the answer file for that, and all that
// both are told of it.
//
// Four have a say in this, which are this server, the boot entry, the group and the machine,
// and the nearest to the machine has the last word. There is no other way to it. So what a
// page shows of a machine is what the machine is sent.
package plan

import (
	"cmp"
	"context"
	"net/netip"
	"slices"

	"gorm.io/gorm"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/db"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/answers"
	"github.com/gonetboot/netboot/services/defaults"
	"github.com/gonetboot/netboot/services/names"
	"github.com/gonetboot/netboot/services/variables"
)

// Plan is what one machine gets.
type Plan struct {
	Machine models.Machine // with its group, if it is in one
	Cards   []Card         // by their names
	Entry   models.BootEntry
	Answers answers.Chosen // its answer file, if it installs by itself

	Variables map[string]variables.Value
}

// Card is one of its network cards. What this says nothing about is as its network has it.
type Card struct {
	models.Interface
	// Network is what its address is of. There is none without an address, or when nobody has
	// said anything of that part of the network.
	Network *models.Network
}

// For says whose plan it is, and what of it is not as it is kept.
type For struct {
	// Machine is one of those here. Without one it is for one that is made up.
	Machine uint64
	// Entry is what it boots, and not what it is set to. It comes with its answer file.
	Entry *models.BootEntry
	// Answers is its answer file, and not the one of what it boots.
	Answers *models.Template
}

// Service makes plans.
type Service struct{ db *gorm.DB }

// New makes one.
func New(gdb *gorm.DB) *Service { return &Service{db: gdb} }

// Make works one out. A machine that has nothing to boot is an error, but for reading an
// answer file, which there is no harm in.
func (s *Service) Make(ctx context.Context, what For) (*Plan, error) {
	tx := s.db.WithContext(ctx)
	machine, networks := example()
	if what.Machine != 0 {
		var err error
		if machine, networks, err = read(tx, what.Machine); err != nil {
			return nil, err
		}
	}

	entry := cmp.Or(what.Entry, machine.Boots())
	if entry == nil {
		if what.Answers == nil {
			return nil, apierr.Invalid("%s has nothing to boot.", machine.Name)
		}
		var err error
		if entry, err = using(tx, what.Answers); err != nil {
			return nil, err
		}
	}
	p := &Plan{Machine: machine, Cards: cards(machine.Interfaces, networks), Entry: *entry, Answers: answers.Chosen{File: what.Answers}}
	if what.Answers == nil {
		p.Answers = answers.For(&machine, entry)
	}
	if file := p.Answers.File; file != nil && file != what.Answers {
		p.Answers.File = &models.Template{}
		if err := tx.Take(p.Answers.File, file.ID).Error; err != nil {
			return nil, gone(err, "This answer file is not here.")
		}
	}

	site, err := defaults.Read(tx)
	if err != nil {
		return nil, err
	}
	p.Variables = said(site, entry, &machine)
	return p, nil
}

// said is all that somebody has set for a machine, which is on this server for all of them, for what
// it boots, for its group and for itself.
func said(site map[string]string, boots *models.BootEntry, m *models.Machine) map[string]variables.Value {
	group := models.Group{}
	if m.Group != nil {
		group = *m.Group
	}
	return variables.Merge(
		variables.Level{From: variables.FromServer, Values: site},
		variables.Level{From: variables.FromBootEntry, Values: boots.Variables},
		variables.Level{From: variables.FromGroup, Values: group.Variables},
		variables.Level{From: variables.FromMachine, Values: m.Variables},
	)
}

func read(tx *gorm.DB, id uint64) (models.Machine, []models.Network, error) {
	var machine models.Machine
	err := answers.With(tx).Preload("Interfaces").Take(&machine, id).Error
	if err != nil {
		return machine, nil, gone(err, "This machine is not here.")
	}
	var networks []models.Network
	return machine, networks, tx.Find(&networks).Error
}

// using is something to boot that an answer file is for: an entry that comes with it, or what a
// group or a machine boots that has chosen it. What there is of that here has a say in what is
// filled in, and only a file that nothing uses gets something made up.
func using(tx *gorm.DB, file *models.Template) (*models.BootEntry, error) {
	for _, chosen := range []*gorm.DB{
		tx.Model(&models.BootEntry{}).Select("id").Where("template_id = ?", file.ID),
		tx.Model(&models.Group{}).Select("boot_entry_id").Where("template_id = ?", file.ID),
		tx.Model(&models.Machine{}).Select("COALESCE(machines.boot_entry_id, machine_groups.boot_entry_id)").
			Joins("LEFT JOIN machine_groups ON machine_groups.id = machines.group_id").Where("machines.template_id = ?", file.ID),
	} {
		var entries []models.BootEntry
		if err := tx.Where("id IN (?)", chosen).Order("id").Limit(1).Find(&entries).Error; err != nil {
			return nil, err
		}
		if len(entries) > 0 {
			return &entries[0], nil
		}
	}
	return &models.BootEntry{Name: "Example", Slug: "example", Method: models.MethodLinux, Arch: models.ArchX8664}, nil
}

func gone(err error, sentence string) error {
	if db.IsNotFound(err) {
		return apierr.NotFound("%s", sentence)
	}
	return err
}

// cards are the interfaces with what their networks say.
func cards(interfaces []models.Interface, networks []models.Network) []Card {
	all := make([]Card, len(interfaces))
	for i, one := range interfaces {
		all[i].Interface = one
		at := slices.IndexFunc(networks, func(n models.Network) bool { return n.Subnet.Contains(one.Address.Addr) })
		if at < 0 {
			continue
		}
		all[i].Network = &networks[at]
		if !one.Gateway.IsValid() {
			all[i].Gateway = networks[at].Gateway
		}
		all[i].MTU = cmp.Or(one.MTU, networks[at].MTU)
	}
	slices.SortFunc(all, func(a, b Card) int { return names.Compare(a.Name, b.Name) })
	// One of them is the machine's face to the others, also when nobody has said which.
	if len(all) > 0 && !slices.ContainsFunc(all, func(c Card) bool { return c.Primary }) {
		all[0].Primary = true
	}
	return all
}

// Primary is the card that it boots over, or nil for a machine without any.
func (p *Plan) Primary() *Card {
	at := slices.IndexFunc(p.Cards, func(c Card) bool { return c.Primary })
	if at < 0 {
		return nil
	}
	return &p.Cards[at]
}

// Unplaced is a card with an address to be set up by hand that no network has, so that nobody
// can say what its netmask is. An installer sets up all but the one it came over that way.
func (p *Plan) Unplaced() *Card {
	for i, card := range p.Cards {
		if card.Address.IsValid() && card.Network == nil && (card.Fixed || !card.Primary) {
			return &p.Cards[i]
		}
	}
	return nil
}

// example is a machine that nobody has, on a network that nobody has either: its addresses are
// those set aside for writing about, so nothing that is copied from it can reach anything.
func example() (models.Machine, []models.Network) {
	address := func(text string) models.IP { return models.IP{Addr: netip.MustParseAddr(text)} }
	machine := models.Machine{
		Name: "example", Stage: models.StageTesting, Token: "example",
		Interfaces: []models.Interface{{Name: "eth0", MAC: "52:54:00:00:00:01", Address: address("192.0.2.10"), Fixed: true, Primary: true}},
	}
	return machine, []models.Network{{
		Name: "Example", Subnet: models.Subnet{Prefix: netip.MustParsePrefix("192.0.2.0/24")},
		Gateway: address("192.0.2.1"), NameServers: []string{"192.0.2.53"}, Domain: "example.com",
	}}
}
