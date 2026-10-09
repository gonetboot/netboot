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
	"github.com/gonetboot/netboot/services/answers"
	"github.com/gonetboot/netboot/services/history"
	"github.com/gonetboot/netboot/services/names"
)

// NewToken is one for the address of an answer file, that nobody can guess.
func NewToken() string { return rand.Text() }

// NotAsked is a machine that was left as it is, and why.
type NotAsked struct {
	ID   uint64
	Name string
	Why  string
}

// Install has those among machines that install something do so when they next boot, over all
// that is on their disks. An install that goes on is given up for it. It says how many it
// asked, and which ones not.
func (s *Service) Install(ctx context.Context, ids ...uint64) (asked int, not []NotAsked, err error) {
	return s.AskAsSeen(ctx, true, nil, ids...)
}

// Start has the others start what they boot, once. It leaves those alone that would install,
// so that no disk is lost when somebody has changed what they boot in the meantime.
func (s *Service) Start(ctx context.Context, ids ...uint64) (asked int, not []NotAsked, err error) {
	return s.AskAsSeen(ctx, false, nil, ids...)
}

// AskAsSeen is one or the other for somebody who has looked at what machines boot, and has made up
// their mind by that. seen is the number of what each of them booted then. It leaves those alone
// that somebody else has set to boot something else in the meantime.
func (s *Service) AskAsSeen(
	ctx context.Context, install bool, seen map[uint64]uint64, ids ...uint64,
) (asked int, not []NotAsked, err error) {
	err = s.tell(ctx, ids, "machines were asked to boot what they are set to", func(tx *gorm.DB, all []models.Machine) ([]models.Machine, error) {
		var some []models.Machine
		not = nil
		for _, machine := range all {
			why := whyNot(&machine, install)
			if entry, looked := seen[machine.ID]; why == "" && looked && machine.Boots().ID != entry {
				why = "It is set to " + machine.Boots().Name + " by now."
			}
			if why != "" {
				not = append(not, NotAsked{ID: machine.ID, Name: machine.Name, Why: why})
				continue
			}
			some = append(some, machine)
		}
		asked = len(some)
		return some, Ask(tx, some...)
	})
	if err != nil {
		return 0, nil, err
	}
	slices.SortFunc(not, func(a, b NotAsked) int { return names.Compare(a.Name, b.Name) })
	return asked, not, nil
}

// whyNot says why a machine is not asked to install what it boots, or to start it.
func whyNot(machine *models.Machine, install bool) string {
	entry := machine.Boots()
	file := answers.For(machine, entry)
	switch {
	case entry == nil:
		return "It has nothing to boot."
	case entry.Lacks() != nil:
		return entry.Name + " is not finished, and cannot be started."
	case machine.Group != nil && machine.Group.Paused:
		return "Network boot is off for " + machine.Group.Name + "."
	case install && !file.Installs():
		return entry.Name + " only starts, and installs nothing."
	case !install && file.Installs():
		return entry.Name + " would install, over all that is on its disk."
	case file.Wrong != nil:
		return apierr.Message(file.Wrong)
	}
	return ""
}

// Ask has machines boot what they are set to when they next ask. It is for whoever gives them
// something to boot, in the transaction that does so, and that has to have been read with them.
func Ask(tx *gorm.DB, machines ...models.Machine) error {
	for _, machine := range machines {
		// Whatever still installs with the old address does not count any more.
		err := tx.Model(&models.Machine{}).Where("id = ?", machine.ID).
			UpdateColumns(map[string]any{"next_boot": models.BootSystem, "token": NewToken()}).Error
		if err != nil {
			return err
		}
		event := models.Event{Kind: models.EventToInstall, MachineID: &machine.ID, System: machine.Boots().Name}
		if !answers.For(&machine, machine.Boots()).Installs() {
			event.Kind = models.EventToStart
		}
		if err := history.Write(tx, event); err != nil {
			return err
		}
	}
	return giveUp(tx.Where("machine_id IN ?", idsOf(machines)))
}

// OwnDisk has machines start from their own disks. One that installs already goes on: its
// disk is being written to, and it is best left to finish.
func (s *Service) OwnDisk(ctx context.Context, ids ...uint64) error {
	return s.tell(ctx, ids, "machines were asked to boot from their own disks", func(tx *gorm.DB, all []models.Machine) ([]models.Machine, error) {
		return all, ToOwnDisk(tx, all...)
	})
}

// ToOwnDisk is OwnDisk for whoever is in a transaction already.
func ToOwnDisk(tx *gorm.DB, machines ...models.Machine) error {
	for _, machine := range machines {
		if machine.NextBoot == models.BootOwnDisk {
			continue
		}
		if err := tx.Model(&models.Machine{}).Where("id = ?", machine.ID).UpdateColumn("next_boot", models.BootOwnDisk).Error; err != nil {
			return err
		}
		if err := history.Write(tx, models.Event{Kind: models.EventOwnDisk, MachineID: &machine.ID}); err != nil {
			return err
		}
	}
	return giveUp(tx.Where("machine_id IN ? AND answered_at IS NULL", idsOf(machines)))
}

// Waiting is the machines that boot what they are set to when they next ask, with what that is.
func Waiting(tx *gorm.DB) ([]models.Machine, error) {
	var all []models.Machine
	err := answers.With(tx).Where("next_boot = ?", models.BootSystem).Order("id").Find(&all).Error
	return all, err
}

// Settle is for whoever changes what machines boot, or what answers the installer of that, once it
// is done and in the same transaction. was is those that it may be about, as they were before.
// Whoever asked them to start something has not said that they may lose what is on their disks. So
// those that would install by now boot from their own disks, and so do those that have nothing left
// to boot: they would begin by themselves as soon as there is something for them again.
func Settle(tx *gorm.DB, was []models.Machine) error {
	asked := map[uint64]bool{} // to install
	for _, machine := range was {
		asked[machine.ID] = machine.NextBoot == models.BootSystem && answers.For(&machine, machine.Boots()).Installs()
	}
	now, err := Several(tx, idsOf(was))
	if err != nil {
		return err
	}
	return ToOwnDisk(tx, slices.DeleteFunc(now, func(m models.Machine) bool {
		entry := m.Boots()
		return entry != nil && (asked[m.ID] || !answers.For(&m, entry).Installs())
	})...)
}

// giveUp ends the installs that go on among those that a query is for.
func giveUp(of *gorm.DB) error {
	return of.Model(&models.Install{}).Where("outcome = ?", models.OutcomeNone).
		UpdateColumns(map[string]any{"outcome": models.OutcomeReplaced, "ended_at": db.Now()}).Error
}

// tell changes machines, all of them or none, and says once which ones it did change.
func (s *Service) tell(
	ctx context.Context, ids []uint64, said string, change func(*gorm.DB, []models.Machine) ([]models.Machine, error),
) error {
	ids = slices.Compact(slices.Sorted(slices.Values(ids)))
	if len(ids) == 0 {
		return nil // Asked for none of them, the database would find all there are.
	}
	var told []models.Machine
	err := db.InTx(ctx, s.db, func(tx *gorm.DB) error {
		// Their rows are written to first, in one order, as with a machine that asks.
		held := tx.Model(&models.Machine{}).Where("id IN ?", ids).UpdateColumn("next_boot", gorm.Expr("next_boot"))
		if held.Error != nil {
			return held.Error
		}
		all, err := Several(tx, ids)
		if err != nil {
			return err
		}
		told, err = change(tx, all)
		return err
	})
	if err != nil || len(told) == 0 {
		return err
	}
	s.log.InfoContext(ctx, said, "machines", names.Some(Called(told)))
	return nil
}

// Several is machines with what they boot and what answers the installer of that, and an error when
// one of them is not here.
func Several(tx *gorm.DB, ids []uint64) ([]models.Machine, error) {
	var all []models.Machine
	if err := answers.With(tx).Order("id").Find(&all, "id IN ?", ids).Error; err != nil {
		return nil, err
	}
	switch gone := len(ids) - len(all); {
	case gone == 0:
		return all, nil
	case len(ids) == 1:
		return nil, apierr.NotFound("This machine is not here any more.")
	case gone == 1:
		return nil, apierr.NotFound("One of these machines is not here any more.")
	default:
		return nil, apierr.NotFound("%d of these machines are not here any more.", gone)
	}
}

// Called is what machines are called, in the order that people have.
func Called(machines []models.Machine) []string {
	all := make([]string, len(machines))
	for i, machine := range machines {
		all[i] = machine.Name
	}
	slices.SortFunc(all, names.Compare)
	return all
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
		one, err := hold(tx, id, asBefore)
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
