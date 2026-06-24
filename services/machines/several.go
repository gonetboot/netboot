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

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/installs"
	"github.com/gonetboot/netboot/services/names"
)

// SetEntry has machines boot something by their own choice, or without one what their groups
// do. They do so once somebody asks them to.
func (s *Service) SetEntry(ctx context.Context, entryID *uint64, ids ...uint64) error {
	return s.set(ctx, ids, "boot_entry", models.BootEntry{}.TableName(), entryID, "This boot entry is not here.")
}

// SetGroup puts machines into a group, or takes them out of theirs.
func (s *Service) SetGroup(ctx context.Context, groupID *uint64, ids ...uint64) error {
	return s.set(ctx, ids, "group", models.Group{}.TableName(), groupID, "This group is not here.")
}

// set gives machines something else of a kind, all of them or none. What there is of it is in
// a table, and missing is said when that has it not.
func (s *Service) set(ctx context.Context, ids []uint64, kind, table string, to *uint64, missing string) error {
	ids = slices.Compact(slices.Sorted(slices.Values(ids)))
	var was []models.Machine
	name := "none"
	err := s.alone(ctx, func(tx *gorm.DB) (err error) {
		if to != nil {
			var called []string
			if err := tx.Table(table).Where("id = ?", *to).Pluck("name", &called).Error; err != nil {
				return err
			}
			if len(called) == 0 {
				wrong := apierr.Fields{}
				wrong.Add(kind+"_id", "%s", missing)
				return wrong.Err()
			}
			name = called[0]
		}
		if was, err = installs.Several(tx, ids); err != nil {
			return err
		}
		if err := tx.Model(&models.Machine{}).Where("id IN ?", ids).Update(kind+"_id", to).Error; err != nil {
			return err
		}
		return installs.Settle(tx, was)
	})
	if err != nil {
		return err
	}
	s.log.InfoContext(ctx, "machines were changed", "machines", names.Some(installs.Called(was)), kind, name)
	return nil
}

// Delete forgets machines, all of them or none, with all that happened to them. How long it
// took to install them still counts.
func (s *Service) Delete(ctx context.Context, ids ...uint64) error {
	ids = slices.Compact(slices.Sorted(slices.Values(ids)))
	var was []models.Machine
	err := s.alone(ctx, func(tx *gorm.DB) (err error) {
		if was, err = installs.Several(tx, ids); err != nil {
			return err
		}
		return tx.Where("id IN ?", ids).Delete(&models.Machine{}).Error
	})
	if err != nil {
		return err
	}
	s.log.InfoContext(ctx, "machines were deleted", "machines", names.Some(installs.Called(was)))
	return nil
}
