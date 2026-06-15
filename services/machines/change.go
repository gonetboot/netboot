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

package machines

import (
	"context"
	"slices"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/db"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/history"
	"github.com/gonetboot/netboot/services/installs"
	"github.com/gonetboot/netboot/services/names"
	"github.com/gonetboot/netboot/services/strangers"
)

// Change is what is to be different about a machine, or what a new one is to be. What is
// nothing stays as it is.
type Change struct {
	Name        *string
	Comment     *string
	Stage       *models.Stage
	Hostname    *string
	GroupID     **uint64 // which can be changed to none
	BootEntryID **uint64 // and so can this
	Cmdline     *string
	Variables   *map[string]string
	// Cards takes the place of all that it has.
	Cards *[]Card
}

func (c Change) put(m *models.Machine) {
	put(&m.Name, c.Name)
	put(&m.Comment, c.Comment)
	put(&m.Stage, c.Stage)
	put(&m.Hostname, c.Hostname)
	put(&m.GroupID, c.GroupID)
	put(&m.BootEntryID, c.BootEntryID)
	put(&m.Cmdline, c.Cmdline)
	put(&m.Variables, c.Variables)
}

func put[T any](field, value *T) {
	if value != nil {
		*field = *value
	}
}

// Add makes one, with its interfaces. If there is something for it to boot, it does so when it
// next boots.
func (s *Service) Add(ctx context.Context, want Change) (*models.Machine, error) {
	added, err := s.add(ctx, []Change{want}, false)
	if err != nil {
		return nil, err
	}
	return &added[0], nil
}

// most is how many machines can be added at once, which is more than anybody has racks for in
// one room.
const most = 1000

// AddAll makes several, all of them or none. What is wrong with one of them is said with its
// place before the field, such as machines.2.name.
func (s *Service) AddAll(ctx context.Context, wants []Change) ([]models.Machine, error) {
	wrong := apierr.Fields{}
	switch {
	case len(wants) == 0:
		wrong.Add("machines", "There is no machine here to add.")
	case len(wants) > most:
		wrong.Add("machines", "%d machines can be added at a time.", most)
	}
	if err := wrong.Err(); err != nil {
		return nil, err
	}
	return s.add(ctx, wants, true)
}

func (s *Service) add(ctx context.Context, wants []Change, several bool) (added []models.Machine, err error) {
	err = s.alone(ctx, func(tx *gorm.DB) error {
		all := make([]draft, len(wants))
		for i, want := range wants {
			all[i] = newDraft(want)
		}
		if err := s.check(tx, all, several); err != nil {
			return err
		}

		added = make([]models.Machine, len(all))
		rows, ids := make([]*models.Machine, len(all)), make([]uint64, len(all))
		for i := range all {
			added[i] = all[i].Machine
			rows[i] = &added[i]
		}
		if err := insert(tx, rows...); err != nil {
			return err
		}
		for i := range added {
			ids[i] = added[i].ID
		}
		return begin(tx, ids)
	})
	if err != nil {
		return nil, err
	}
	s.log.InfoContext(ctx, "machines were added", "machines", names.Some(installs.Called(added)))
	return added, nil
}

// atOnce is how many rows go into one statement. No engine takes any number of values.
const atOnce = 200

// insert adds machines with their cards.
func insert(tx *gorm.DB, machines ...*models.Machine) error {
	for some := range slices.Chunk(machines, atOnce) {
		if err := tx.Omit(clause.Associations).Create(some).Error; err != nil {
			return err
		}
	}
	if err := insertCards(tx, machines...); err != nil {
		return err
	}
	for _, machine := range machines {
		if err := history.Write(tx, models.Event{Kind: models.EventAdded, MachineID: &machine.ID}); err != nil {
			return err
		}
	}
	return nil
}

// insertCards adds the cards of machines that have none. Nobody has to add those any more that
// asked to boot over one of them.
func insertCards(tx *gorm.DB, machines ...*models.Machine) error {
	var cards []*models.Interface
	for _, machine := range machines {
		for i := range machine.Interfaces {
			card := &machine.Interfaces[i]
			card.ID, card.MachineID = 0, machine.ID
			cards = append(cards, card)
		}
	}
	for some := range slices.Chunk(cards, atOnce) {
		if err := tx.Create(some).Error; err != nil {
			return err
		}
		macs := make([]models.MAC, len(some))
		for i, card := range some {
			macs[i] = card.MAC
		}
		if err := strangers.Added(tx, macs...); err != nil {
			return err
		}
	}
	return nil
}

// begin has machines boot what there is for them to boot. Those whose group is off are not
// asked to, or they would begin whenever somebody switches that on.
func begin(tx *gorm.DB, ids []uint64) error {
	all, err := installs.Several(tx, ids)
	if err != nil {
		return err
	}
	return installs.Ask(tx, slices.DeleteFunc(all, func(m models.Machine) bool {
		return m.Boots() == nil || m.Group != nil && m.Group.Paused
	})...)
}

// changed is the columns that somebody can change. The others are written to while a machine
// boots, and what is kept of that must not be lost.
var changed = []string{"name", "comment", "stage", "hostname", "group_id", "boot_entry_id", "cmdline", "variables", "updated_at"}

// Change changes one.
func (s *Service) Change(ctx context.Context, id uint64, change Change) (*One, error) {
	var name string
	err := s.alone(ctx, func(tx *gorm.DB) error {
		was, err := installs.Several(tx, []uint64{id})
		if err != nil {
			return err
		}
		all := []draft{draftOf(was[0], change)}
		if err := s.check(tx, all, false); err != nil {
			return err
		}
		to := &all[0]
		name = to.Name
		if err := tx.Model(&to.Machine).Select(changed).Updates(&to.Machine).Error; err != nil {
			return err
		}
		if change.Cards != nil {
			if err := tx.Where("machine_id = ?", id).Delete(&models.Interface{}).Error; err != nil {
				return err
			}
			if err := insertCards(tx, &to.Machine); err != nil {
				return err
			}
		}
		if err := settle(tx, was); err != nil {
			return err
		}
		// Whoever chooses something for a machine that had nothing wants it to boot that.
		if was[0].Boots() == nil && change.BootEntryID != nil && *change.BootEntryID != nil {
			return begin(tx, []uint64{id})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	s.log.InfoContext(ctx, "a machine was changed", "machine", name)
	return s.Get(ctx, id)
}

// settle has those of some machines boot from their own disks that would install something now
// and nobody asked to. They waited to start what installs nothing, or had nothing to boot, and
// have been set to boot something else since they were as was says.
func settle(tx *gorm.DB, was []models.Machine) error {
	ids, installed := make([]uint64, len(was)), map[uint64]bool{}
	for i, machine := range was {
		ids[i], installed[machine.ID] = machine.ID, machine.Boots() != nil && machine.Boots().Installs()
	}
	now, err := installs.Several(tx, ids)
	if err != nil {
		return err
	}
	var back []models.Machine
	for _, machine := range now {
		if entry := machine.Boots(); entry == nil || entry.Installs() && !installed[machine.ID] {
			back = append(back, machine)
		}
	}
	return installs.ToOwnDisk(tx, back...)
}

// alone runs fn while nobody else adds or changes a machine. Two at once would otherwise both
// find a name or an address free, or one of them would write back what the other has changed.
func (s *Service) alone(ctx context.Context, fn func(tx *gorm.DB) error) error {
	return db.InTx(ctx, s.db, func(tx *gorm.DB) error {
		if err := db.Alone(tx, models.Machine{}.TableName()); err != nil {
			return err
		}
		return fn(tx)
	})
}
