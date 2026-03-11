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
	"time"

	"gorm.io/gorm"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/db"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/history"
)

// Request is a machine that asks for something.
type Request struct {
	Machine uint64
	From    models.IP
	// Look is somebody who wants to know what the machine would be told. That is no step.
	Look bool
}

// Told is what a machine is told when it asks what to boot: a script, or without one its own
// disk, and mostly why.
type Told struct {
	Script string
	Why    string
	// Trouble is that this is not how it was meant to go, which is for whoever stands in front
	// of the machine to know.
	Trouble bool
}

// order is what has been decided to tell a machine.
type order int

const (
	ownDisk order = iota
	system        // what it is set to boot
	stop          // its own disk, because something went wrong
)

// Boot tells a machine what to boot. script writes the one for what it is set to, and is
// asked only when that is what it is told.
func (s *Service) Boot(ctx context.Context, r Request, script func() (string, error)) (Told, error) {
	tx := s.db.WithContext(ctx)
	one, err := find(tx, r.Machine)
	if err != nil {
		return Told{}, err
	}
	what, why, err := one.next(tx)
	if err != nil {
		return Told{}, err
	}
	var told Told
	if what == system {
		if told.Script, err = script(); err != nil {
			if apierr.CodeOf(err) == "" {
				return Told{}, err // which is the server's fault, and may be gone in a minute
			}
			what, why = stop, apierr.Message(err)
		}
	}
	told.Why, told.Trouble = why, what == stop
	if r.Look {
		return told, nil
	}

	err = db.InTx(ctx, s.db, func(tx *gorm.DB) error {
		now := db.Now()
		one, err := hold(tx, r.Machine, "last_boot_at", now)
		if err != nil {
			return err
		}
		switch what {
		case system:
			return one.begin(tx, r, now)
		case stop:
			return one.stop(tx, r, now, why)
		default:
			return one.start(tx, r, now, why)
		}
	})
	if err == nil && what == stop {
		s.log.WarnContext(ctx, "a machine was sent to its own disk", "machine", one.Name, "reason", why)
	}
	return told, err
}

const (
	cameBack = "It asked to boot again before its installer had said that it was done."
	nothing  = "It has nothing to boot."
)

// next decides what a machine is told when it asks what to boot.
func (one *subject) next(tx *gorm.DB) (order, string, error) {
	if install := one.running(); install != nil && install.AnsweredAt != nil {
		return stop, cameBack, nil
	}
	if !one.Asked() {
		if again, err := one.justBooted(tx); err != nil || again {
			return system, "", err
		}
		if one.NextBoot == models.BootSystem {
			return ownDisk, "Network boot is off for " + one.Group.Name + ".", nil
		}
		return ownDisk, "", nil
	}
	if one.entry == nil {
		return ownDisk, nothing, nil
	}
	if one.entry.Lacks() != nil {
		return ownDisk, one.entry.Name + " is not finished, and cannot be started.", nil
	}
	return system, "", nil
}

// justBooted reports whether a machine was given a script a moment ago that it is given only
// once. One that did not arrive whole is asked for again at once.
func (one *subject) justBooted(tx *gorm.DB) (bool, error) {
	if one.entry == nil || one.entry.Installs() || one.entry.Lacks() != nil {
		return false, nil
	}
	var last []models.Event
	err := tx.Where("machine_id = ?", one.ID).Order("id DESC").Limit(1).Find(&last).Error
	return len(last) > 0 && last[0].Kind == models.EventBooted && last[0].System == one.entry.Name &&
		db.Now().Sub(last[0].At) < history.Again, err
}

// begin writes down that a machine has its boot script. What installs is on its way then, and
// until it has asked for its answer file it can begin anew as often as it likes: nothing is
// on its disk yet. What does not install is given once.
func (one *subject) begin(tx *gorm.DB, r Request, now time.Time) error {
	entry := one.entry
	if entry == nil {
		return nil // somebody took it away in this very moment
	}
	event := models.Event{Kind: models.EventBooted, Address: r.From, System: entry.Name}
	if !entry.Installs() {
		if err := one.toOwnDisk(tx, map[string]any{}); err != nil {
			return err
		}
		return one.write(tx, nil, event)
	}
	return one.write(tx, one.install(now), event)
}

// install is the one that a machine is at, or begins now.
func (one *subject) install(now time.Time) *models.Install {
	install := one.running()
	if install == nil {
		install = &models.Install{MachineID: &one.ID}
	}
	install.StartedAt = now
	if one.entry != nil {
		install.BootEntryID, install.System = &one.entry.ID, one.entry.Name
	}
	// Its bootloader is of the same boot when there was no script since, and no long wait.
	if at := one.BootloaderAt; at != nil && now.Sub(*at) < oneBoot {
		install.BootloaderAt = at
	}
	return install
}

// oneBoot is the longest that a machine takes from its bootloader to its boot script.
const oneBoot = 5 * time.Minute

// stop writes down that an install ended before it was done, or before it began.
func (one *subject) stop(tx *gorm.DB, r Request, now time.Time, why string) error {
	install := one.running()
	if install == nil {
		install = one.install(now)
	}
	install.EndedAt, install.Outcome, install.Reason = &now, models.OutcomeStopped, why
	if why == cameBack {
		install.RestartedAt = &now
	}
	if err := one.toOwnDisk(tx, map[string]any{}); err != nil {
		return err
	}
	return one.write(tx, install, models.Event{Kind: models.EventStopped, Address: r.From, System: install.System, Detail: why})
}

// start writes down that a machine goes on to its own disk, which is the last step of an
// install that went well.
func (one *subject) start(tx *gorm.DB, r Request, now time.Time, why string) error {
	var install *models.Install
	if one.last != nil && one.last.Outcome == models.OutcomeFinished && one.last.RestartedAt == nil {
		install = one.last
		install.RestartedAt = &now
	}
	return one.write(tx, install, models.Event{Kind: models.EventOwnDisk, Address: r.From, Detail: why})
}

// Bootloader writes down that a machine asked for its first program.
func (s *Service) Bootloader(ctx context.Context, id uint64) error {
	return s.db.WithContext(ctx).Model(&models.Machine{}).Where("id = ?", id).UpdateColumn("bootloader_at", db.Now()).Error
}
