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
	"cmp"
	"context"
	"reflect"
	"slices"

	"gorm.io/gorm"

	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/installs"
	"github.com/gonetboot/netboot/services/names"
)

// Wanted is a machine as it is to be: one that is here, or without an ID a new one.
type Wanted struct {
	ID uint64
	Change
}

// Put has machines be what somebody wants, all of them or none, and gives them back as they are
// kept. It counts how they are in the end, so two of them can have each other's address, though
// not each other's name. What is wrong with one is said with its place before the field, such as
// machines.2.name. Nothing is written of those that are so already.
//
// It is for whoever sees to what machines boot next: a new one boots from its own disk, and the
// others go on as they were.
func (s *Service) Put(ctx context.Context, wants []Wanted) ([]models.Machine, error) {
	var kept, written []models.Machine
	err := s.alone(ctx, func(tx *gorm.DB) error {
		written = nil
		was, err := read(tx, wants)
		if err != nil {
			return err
		}
		all := make([]draft, len(wants))
		for i, want := range wants {
			if all[i] = newDraft(want.Change); want.ID != 0 {
				all[i] = draftOf(was[want.ID], want.Change)
			}
		}
		if err := s.check(tx, all, true); err != nil {
			return err
		}

		kept = make([]models.Machine, len(all))
		var added, rewired []*models.Machine
		for i := range all {
			kept[i] = all[i].Machine
			to := &kept[i]
			if to.ID == 0 {
				added, written = append(added, to), append(written, *to)
				continue
			}
			from := was[to.ID]
			if slices.Equal(bare(from.Interfaces), bare(to.Interfaces)) {
				to.Interfaces = from.Interfaces
				if reflect.DeepEqual(from, *to) {
					continue
				}
			} else {
				rewired = append(rewired, to)
			}
			if err := tx.Model(to).Select(changed).Updates(to).Error; err != nil {
				return err
			}
			written = append(written, *to)
		}
		if err := replaceCards(tx, rewired); err != nil {
			return err
		}
		return insert(tx, added...)
	})
	if err != nil {
		return nil, err
	}
	if written != nil {
		s.log.InfoContext(ctx, "machines were added or changed", "machines", names.Some(installs.Called(written)))
	}
	return kept, nil
}

// read is those of the machines that are here, with their interfaces.
func read(tx *gorm.DB, wants []Wanted) (map[uint64]models.Machine, error) {
	var ids []uint64
	for _, want := range wants {
		if want.ID != 0 {
			ids = append(ids, want.ID)
		}
	}
	all, err := installs.Several(tx.Preload("Interfaces"), ids)
	if err != nil {
		return nil, err
	}
	here := make(map[uint64]models.Machine, len(all))
	for _, machine := range all {
		machine.Group, machine.BootEntry, machine.Template = nil, nil, nil // which can be others afterwards
		here[machine.ID] = machine
	}
	return here, nil
}

// bare is interfaces by their names, with nothing of them but what somebody can say.
func bare(cards []models.Interface) []models.Interface {
	cards = slices.Clone(cards)
	for i := range cards {
		cards[i].ID, cards[i].MachineID = 0, 0
	}
	slices.SortFunc(cards, func(a, b models.Interface) int { return cmp.Compare(a.Name, b.Name) })
	return cards
}

// replaceCards has machines have the interfaces that they are given. Those that they had go
// first, all of them, because one can be given what another one had.
func replaceCards(tx *gorm.DB, machines []*models.Machine) error {
	for some := range slices.Chunk(machines, atOnce) {
		ids := make([]uint64, len(some))
		for i, machine := range some {
			ids[i] = machine.ID
		}
		if err := tx.Where("machine_id IN ?", ids).Delete(&models.Interface{}).Error; err != nil {
			return err
		}
	}
	return insertCards(tx, machines...)
}

// Vacate takes the addresses of these interfaces from them, for whoever gives them others with
// Put. Until then nothing is in the way of a network that they were on.
func (s *Service) Vacate(ctx context.Context, cards ...uint64) error {
	return s.alone(ctx, func(tx *gorm.DB) error {
		for some := range slices.Chunk(cards, atOnce) {
			if err := tx.Model(&models.Interface{}).Where("id IN ?", some).UpdateColumn("address", nil).Error; err != nil {
				return err
			}
		}
		return nil
	})
}
