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

package history

import (
	"cmp"
	"context"
	"math"
	"slices"

	"gorm.io/gorm"

	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/states"
)

// Service reads what is written down.
type Service struct {
	db       *gorm.DB
	machines *states.Service
}

// New makes one.
func New(gdb *gorm.DB, machines *states.Service) *Service {
	return &Service{db: gdb, machines: machines}
}

// Kinds is every kind of thing that can happen.
var Kinds = []models.EventKind{
	models.EventAdded, models.EventToInstall, models.EventToStart, models.EventBooted, models.EventStarted,
	models.EventFinished, models.EventStopped, models.EventOwnDisk, models.EventStranger,
}

// Event is something that happened, with the machine as it is now. There is none when nobody
// has added it. One that somebody added since it asked is known by now.
type Event struct {
	models.Event
	Machine *states.Machine
}

// Look says what somebody wants to read: what happened to one machine or to those that are in
// a group now, and of which kinds. What it does not say is left open.
type Look struct {
	MachineID uint64
	GroupID   uint64
	Kinds     []models.EventKind

	// Before is the event to go on from. Counting how many were read does not find that place
	// again, because new ones keep coming in at the top.
	Before uint64
	Limit  int
}

// Read is the last of what happened, the newest first, and whether there is more before it.
func (s *Service) Read(ctx context.Context, look Look) (events []Event, more bool, err error) {
	rows, err := newest(s.db.WithContext(ctx), look, look.Limit+1)
	if err != nil {
		return nil, false, err
	}
	fleet, err := s.machines.All(ctx)
	if err != nil {
		return nil, false, err
	}
	is := make(map[uint64]*states.Machine, len(fleet.Machines))
	for i := range fleet.Machines {
		is[fleet.Machines[i].ID] = &fleet.Machines[i]
	}
	more = len(rows) > look.Limit
	rows = rows[:min(len(rows), look.Limit)]
	added, err := s.added(ctx, rows)
	if err != nil {
		return nil, false, err
	}
	events = make([]Event, len(rows))
	for i := range events {
		events[i].Event = rows[i]
		if id := rows[i].MachineID; id != nil {
			events[i].Machine = is[*id]
		} else {
			events[i].Machine = is[added[rows[i].MAC]]
		}
	}
	return events, more, nil
}

// added finds the machines that asked before somebody had added them, by their MAC.
func (s *Service) added(ctx context.Context, rows []models.Event) (map[models.MAC]uint64, error) {
	var macs []models.MAC
	for _, row := range rows {
		if row.MachineID == nil {
			macs = append(macs, row.MAC)
		}
	}
	if len(macs) == 0 {
		return nil, nil
	}
	var known []models.Interface
	if err := s.db.WithContext(ctx).Select("mac", "machine_id").Where("mac IN ?", macs).Find(&known).Error; err != nil {
		return nil, err
	}
	of := make(map[models.MAC]uint64, len(known))
	for _, one := range known {
		of[one.MAC] = one.MachineID
	}
	return of, nil
}

// newest is the last events that somebody looks for.
//
// To find those of a group or of several kinds at once, an engine reads all that its machines
// ever did, or all that any did, and a large fleet does a million things in a few months. An
// index has those of one machine and of one kind in order. So each of them is read by itself,
// and only as far back as it can still matter.
func newest(tx *gorm.DB, look Look, limit int) ([]models.Event, error) {
	parts, err := look.parts(tx)
	if err != nil {
		return nil, err
	}
	var all []models.Event
	for _, of := range parts {
		after := uint64(0)
		if len(all) == limit {
			after = all[limit-1].ID
		}
		if of.Newest <= after {
			break // Neither did those that follow do anything since.
		}
		var some []models.Event
		if err := look.at(tx, of).Where("id > ?", after).Order("id DESC").Limit(limit).Find(&some).Error; err != nil {
			return nil, err
		}
		all = append(all, some...)
		slices.SortFunc(all, func(a, b models.Event) int { return cmp.Compare(b.ID, a.ID) })
		all = all[:min(len(all), limit)]
	}
	return all, nil
}

// part is the events of one machine, of one kind, or of both.
type part struct {
	MachineID uint64
	Kind      models.EventKind
	Newest    uint64 // the last of them, or none
}

// parts is what has to be read, beginning with the one that something happened in last.
func (l Look) parts(tx *gorm.DB) ([]part, error) {
	kinds := slices.Compact(slices.Sorted(slices.Values(l.Kinds)))
	if len(kinds) == 0 {
		kinds = []models.EventKind{""} // whichever it is
	}
	var all []part
	for _, kind := range kinds {
		if l.GroupID == 0 {
			all = append(all, part{MachineID: l.MachineID, Kind: kind, Newest: math.MaxUint64})
			continue
		}
		last := l.at(tx, part{Kind: kind}).Select("MAX(id)").Where("machine_id = machines.id")
		its := tx.Model(&models.Machine{}).Select("id AS machine_id, ? AS kind, (?) AS newest", kind, last).Where("group_id = ?", l.GroupID)
		if l.MachineID > 0 {
			its = its.Where("id = ?", l.MachineID)
		}
		var some []part
		if err := its.Scan(&some).Error; err != nil {
			return nil, err
		}
		all = append(all, some...)
	}
	slices.SortFunc(all, func(a, b part) int { return cmp.Compare(b.Newest, a.Newest) })
	return all, nil
}

// at is the events of a part, up to the one to go on from.
func (l Look) at(tx *gorm.DB, of part) *gorm.DB {
	tx = tx.Model(&models.Event{})
	if of.MachineID > 0 {
		tx = tx.Where("machine_id = ?", of.MachineID)
	}
	if of.Kind != "" {
		tx = tx.Where("kind = ?", of.Kind)
	}
	if l.Before > 0 {
		tx = tx.Where("id < ?", l.Before)
	}
	return tx
}
