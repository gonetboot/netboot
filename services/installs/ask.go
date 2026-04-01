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

package installs

import (
	"context"
	"crypto/rand"
	"slices"

	"gorm.io/gorm"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/db"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/history"
	"github.com/gonetboot/netboot/services/names"
)

// NewToken is one for the address of an answer file, that nobody can guess.
func NewToken() string { return rand.Text() }

// Ask has machines boot what they are set to when they next ask: install it, over all that is
// on their disks, or start it. An install that goes on is given up for it. All of them are
// asked, or none.
func (s *Service) Ask(ctx context.Context, ids ...uint64) error {
	return s.tell(ctx, ids, "machines were asked to boot what they are set to", func(tx *gorm.DB, all []models.Machine) error {
		var without []string
		for _, machine := range all {
			if machine.Boots() == nil {
				without = append(without, machine.Name)
			}
		}
		if len(without) == 1 {
			return apierr.Conflict("%s has nothing to boot yet. Choose what it boots first.", without[0])
		}
		if len(without) > 1 {
			return apierr.Conflict("%s have nothing to boot yet. Choose what they boot first.", names.Some(without))
		}

		for _, machine := range all {
			// Whatever still installs with the old address does not count any more.
			err := tx.Model(&machine).UpdateColumns(map[string]any{"next_boot": models.BootSystem, "token": NewToken()}).Error
			if err != nil {
				return err
			}
			event := models.Event{Kind: models.EventToInstall, MachineID: &machine.ID, System: machine.Boots().Name}
			if !machine.Boots().Installs() {
				event.Kind = models.EventToStart
			}
			if err := history.Write(tx, event); err != nil {
				return err
			}
		}
		return giveUp(tx.Where("machine_id IN ?", idsOf(all)))
	})
}

// OwnDisk has machines start from their own disks. One that installs already goes on: its
// disk is being written to, and it is best left to finish.
func (s *Service) OwnDisk(ctx context.Context, ids ...uint64) error {
	return s.tell(ctx, ids, "machines were asked to boot from their own disks", func(tx *gorm.DB, all []models.Machine) error {
		for _, machine := range all {
			if machine.NextBoot == models.BootOwnDisk {
				continue
			}
			if err := tx.Model(&machine).UpdateColumn("next_boot", models.BootOwnDisk).Error; err != nil {
				return err
			}
			if err := history.Write(tx, models.Event{Kind: models.EventOwnDisk, MachineID: &machine.ID}); err != nil {
				return err
			}
		}
		return giveUp(tx.Where("machine_id IN ? AND answered_at IS NULL", idsOf(all)))
	})
}

// giveUp ends the installs that go on among those that a query is for.
func giveUp(of *gorm.DB) error {
	return of.Model(&models.Install{}).Where("outcome = ?", models.OutcomeNone).
		UpdateColumns(map[string]any{"outcome": models.OutcomeReplaced, "ended_at": db.Now()}).Error
}

// tell changes machines, all of them or none, and says so once.
func (s *Service) tell(ctx context.Context, ids []uint64, said string, change func(*gorm.DB, []models.Machine) error) error {
	ids = slices.Compact(slices.Sorted(slices.Values(ids)))
	if len(ids) == 0 {
		return nil // Asked for none of them, the database would find all there are.
	}
	var all []models.Machine
	err := db.InTx(ctx, s.db, func(tx *gorm.DB) error {
		// Their rows are written to first, in one order, as with a machine that asks.
		held := tx.Model(&models.Machine{}).Where("id IN ?", ids).UpdateColumn("next_boot", gorm.Expr("next_boot"))
		if held.Error != nil {
			return held.Error
		}
		all = nil
		if err := tx.Preload("Group.BootEntry").Preload("BootEntry").Order("id").Find(&all, ids).Error; err != nil {
			return err
		}
		if len(all) < len(ids) {
			return apierr.NotFound("%d of these machines are not here any more.", len(ids)-len(all))
		}
		return change(tx, all)
	})
	if err != nil {
		return err
	}
	called := make([]string, len(all))
	for i, machine := range all {
		called[i] = machine.Name
	}
	slices.SortFunc(called, names.Compare)
	s.log.InfoContext(ctx, said, "machines", names.Some(called))
	return nil
}

func idsOf(all []models.Machine) []uint64 {
	ids := make([]uint64, len(all))
	for i, machine := range all {
		ids[i] = machine.ID
	}
	return ids
}

// DidFinish is somebody who says that an install went well of which nothing was heard, or
// which said that it had stopped. When that was, nobody knows.
func (s *Service) DidFinish(ctx context.Context, id uint64) error {
	return db.InTx(ctx, s.db, func(tx *gorm.DB) error {
		one, err := hold(tx, id, "last_boot_at", gorm.Expr("last_boot_at"))
		if err != nil {
			return err
		}
		install := one.last
		if install == nil || (install.Outcome != models.OutcomeNone && install.Outcome != models.OutcomeStopped) {
			return apierr.Conflict("%s has no install that could have finished.", one.Name)
		}
		install.EndedAt, install.Outcome, install.Reason = nil, models.OutcomeFinished, ""
		if err := one.toOwnDisk(tx, map[string]any{"token": NewToken()}); err != nil {
			return err
		}
		s.log.InfoContext(ctx, "an install was said to have finished", "machine", one.Name)
		return one.write(tx, install, models.Event{Kind: models.EventFinished, System: install.System})
	})
}
