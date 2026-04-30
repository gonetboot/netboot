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

// Package machines is the machines that boot from here: which there are, what each of them is
// set to, and how somebody adds, changes and removes them.
package machines

import (
	"context"
	"log/slog"
	"time"

	"gorm.io/gorm"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/networks"
	"github.com/gonetboot/netboot/services/plan"
	"github.com/gonetboot/netboot/services/states"
)

// Service looks after them.
type Service struct {
	db       *gorm.DB
	log      *slog.Logger
	states   *states.Service
	networks *networks.Service
	plans    *plan.Service
}

// New makes one.
func New(gdb *gorm.DB, log *slog.Logger, doing *states.Service, on *networks.Service, plans *plan.Service) *Service {
	return &Service{db: gdb, log: log, states: doing, networks: on, plans: plans}
}

// Machine is what a list says of one.
type Machine struct {
	states.Machine
	// MAC and Address are those of the card that it boots over.
	MAC     models.MAC
	Address models.IP
}

// All is every machine by name, and every group with what it boots.
func (s *Service) All(ctx context.Context) ([]Machine, []models.Group, error) {
	fleet, err := s.states.All(ctx)
	if err != nil {
		return nil, nil, err
	}
	tx := s.db.WithContext(ctx)
	var cards []models.Interface
	if err := tx.Select("machine_id", "mac", "address").Where("is_primary = ?", true).Find(&cards).Error; err != nil {
		return nil, nil, err
	}
	of := make(map[uint64]models.Interface, len(cards))
	for _, card := range cards {
		of[card.MachineID] = card
	}
	all := make([]Machine, len(fleet.Machines))
	for i, machine := range fleet.Machines {
		all[i] = Machine{Machine: machine, MAC: of[machine.ID].MAC, Address: of[machine.ID].Address}
	}
	var groups []models.Group
	entry := func(tx *gorm.DB) *gorm.DB { return tx.Select("id", "name", "icon") }
	return all, groups, tx.Preload("BootEntry", entry).Select("id", "name", "boot_entry_id", "paused").Find(&groups).Error
}

// One is all there is to say of a machine.
type One struct {
	Machine
	// Plan is what it gets: what it is set to, and what its answer file is told.
	Plan *plan.Plan
	// Usual is how long an install of what it boots takes here, and nothing before one has ended.
	Usual time.Duration
	// Last is its last install, if it had one.
	Last *models.Install
	// Others is those that are in its group besides it.
	Others []states.Machine
}

// Get is one of them.
func (s *Service) Get(ctx context.Context, id uint64) (*One, error) {
	fleet, err := s.states.All(ctx)
	if err != nil {
		return nil, err
	}
	is := fleet.Of(func(m *states.Machine) bool { return m.ID == id })
	if len(is) == 0 {
		return nil, apierr.NotFound("This machine is not here.")
	}
	one := &One{Machine: Machine{Machine: is[0]}}
	what := plan.For{Machine: id}
	if one.BootEntryID == nil {
		what.Entry = &models.BootEntry{} // The rest of what it gets can still be said.
	} else {
		one.Usual, _ = fleet.Usual(*one.BootEntryID)
	}
	if one.Plan, err = s.plans.Make(ctx, what); err != nil {
		return nil, err
	}
	if primary := one.Plan.Primary(); primary != nil {
		one.MAC, one.Address = primary.MAC, primary.Address
	}
	if one.GroupID != nil {
		one.Others = fleet.Of(func(m *states.Machine) bool { return m.ID != id && m.GroupID != nil && *m.GroupID == *one.GroupID })
	}
	var last []models.Install
	if err := s.db.WithContext(ctx).Where("machine_id = ?", id).Order("id DESC").Limit(1).Find(&last).Error; err != nil {
		return nil, err
	}
	if len(last) > 0 {
		one.Last = &last[0]
	}
	return one, nil
}
