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
	"cmp"
	"context"
	"fmt"
	"slices"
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
	// Token is what was in the address that it asked by. Its installer has no other way to say
	// which machine it is, and iPXE has none.
	Token string
	From  models.IP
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

// order is what a machine is to do.
type order int

const (
	ownDisk order = iota
	system        // what it is set to boot
	stop          // its own disk, because something went wrong
)

// decision is what a machine is told, for as long as nobody decides something else.
type decision struct {
	order
	why         string
	entry, file uint64 // what it is set to boot, and what answers the installer of that, if anything
}

// Boot tells a machine what to boot. script writes the one for what it is set to, and is
// asked only when that is what it is told.
func (s *Service) Boot(ctx context.Context, r Request, script func() (string, error)) (Told, error) {
	for {
		told, holds, err := s.boot(ctx, r, script)
		if err != nil {
			return Told{}, err
		}
		if holds {
			return told, nil
		}
	}
}

// boot does so, and reports whether it still holds when it is written down. It takes a moment to
// write a script, and somebody may just then have the machine start from its own disk, or have
// it boot something else. No machine is wiped that somebody has just said it of.
func (s *Service) boot(ctx context.Context, r Request, script func() (string, error)) (told Told, holds bool, err error) {
	tx := s.db.WithContext(ctx)
	one, err := find(tx, r.Machine)
	if err != nil {
		return told, false, err
	}
	decided, err := one.next(tx)
	if err != nil {
		return told, false, err
	}
	what, why := decided.order, decided.why
	if what == system {
		if told.Script, err = script(); err != nil {
			if apierr.CodeOf(err) == "" {
				return told, false, err // which is the server's fault, and may be gone in a minute
			}
			what, why = stop, apierr.Message(err)
		}
	}
	told.Why, told.Trouble = why, what == stop
	if r.Look {
		return told, true, nil
	}

	err = db.InTx(ctx, s.db, func(tx *gorm.DB) error {
		now := db.Now()
		one, err := hold(tx, r.Machine, now)
		if err != nil {
			return err
		}
		next, err := one.next(tx)
		if holds = err == nil && next == decided; !holds {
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
	if err == nil && holds {
		s.wasTold(ctx, one, what, why)
	}
	return told, holds, err
}

// wasTold has the log say what a machine was told, which is the first thing to look at when it
// does something else.
func (s *Service) wasTold(ctx context.Context, one *subject, what order, why string) {
	log := s.log.With("machine", one.Name)
	switch {
	case what == stop:
		log.WarnContext(ctx, "a machine was sent to its own disk", "reason", why)
	case what == ownDisk && why == "":
		log.InfoContext(ctx, "a machine was sent to its own disk")
	case what == ownDisk:
		log.InfoContext(ctx, "a machine was sent to its own disk", "reason", why)
	case one.file.Installs():
		log.InfoContext(ctx, "a machine was told to install", "system", one.entry.Name)
	default:
		log.InfoContext(ctx, "a machine was told to start something", "system", one.entry.Name)
	}
}

const (
	cameBack = "It asked to boot again before its installer had said that it was done."
	nothing  = "It has nothing to boot."
)

// next decides what a machine is told when it asks what to boot.
func (one *subject) next(tx *gorm.DB) (decision, error) {
	told := func(what order, why string) (decision, error) {
		d := decision{order: what, why: why}
		if one.entry != nil {
			d.entry = one.entry.ID
		}
		if one.file.Installs() {
			d.file = one.file.File.ID
		}
		return d, nil
	}
	if install := one.running(); install != nil && install.AnsweredAt != nil {
		return told(stop, cameBack)
	}
	if !one.Asked() {
		again, err := one.justBooted(tx)
		switch {
		case err != nil:
			return decision{}, err
		case again:
			return told(system, "")
		case one.NextBoot == models.BootSystem:
			return told(ownDisk, "Network boot is off for "+one.Group.Name+".")
		}
		return told(ownDisk, "")
	}
	if one.entry == nil {
		return told(ownDisk, nothing)
	}
	if one.entry.Lacks() != nil {
		return told(ownDisk, one.entry.Name+" is not finished, and cannot be started.")
	}
	if one.file.Wrong != nil {
		return told(ownDisk, apierr.Message(one.file.Wrong))
	}
	return told(system, "")
}

// justBooted reports whether a machine was given a script a moment ago that it is given only
// once. One that did not arrive whole is asked for again at once.
func (one *subject) justBooted(tx *gorm.DB) (bool, error) {
	if one.entry == nil || one.file.Installs() || one.entry.Lacks() != nil {
		return false, nil
	}
	last, err := one.lastEvent(tx)
	return last.Kind == models.EventBooted && last.System == one.entry.Name && db.Now().Sub(last.At) < history.Again, err
}

// lastEvent is what happened to a machine last, and empty if nothing has.
func (one *subject) lastEvent(tx *gorm.DB) (models.Event, error) {
	var last []models.Event
	err := tx.Where("machine_id = ?", one.ID).Order("id DESC").Limit(1).Find(&last).Error
	if err != nil || len(last) == 0 {
		return models.Event{}, err
	}
	return last[0], nil
}

// begin writes down that a machine has its boot script. What installs is on its way then, and
// until it has asked for its answer file it can begin anew as often as it likes: nothing is
// on its disk yet. What does not install is given once.
func (one *subject) begin(tx *gorm.DB, r Request, now time.Time) error {
	event := models.Event{Kind: models.EventBooted, Address: r.From, System: one.entry.Name}
	if !one.file.Installs() {
		if err := one.toOwnDisk(tx, map[string]any{}); err != nil {
			return err
		}
		// Something that did not even start before this has been seen to by whoever asked for this.
		if last := one.last; last != nil && last.Outcome == models.OutcomeStopped && last.AnsweredAt == nil {
			last.Outcome = models.OutcomeReplaced
			return one.write(tx, last, event)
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

// Refusal is what iPXE knows of why nothing started.
type Refusal struct {
	SecureBoot bool   // the firmware starts only what somebody has signed that it trusts
	Error      uint32 // the number that iPXE has for what went wrong, or 0
}

// Unsigned reports whether it was Secure Boot. What the firmware answered is in the last eight bits
// of the number, where the first eight say that it is the firmware's.
func (r Refusal) Unsigned() bool {
	const firmwares, accessDenied, securityViolation = 0x7F, 0x8F, 0x9A
	said := r.Error & 0xFF
	return r.SecureBoot && r.Error>>24 == firmwares && (said == accessDenied || said == securityViolation)
}

// why is that in a sentence.
func (r Refusal) why(system string) string {
	switch {
	case r.Unsigned():
		return "It has Secure Boot on, and refused to start " + system + "."
	case r.Error != 0:
		return fmt.Sprintf("It could not start %s (https://ipxe.org/%08x).", system, r.Error)
	}
	return "It could not start " + system + "."
}

// Refused is iPXE that could not start what it was just told to, which is written down once. The
// machine goes to its own disk from now on, as it would come to the same end each time. It says why.
func (s *Service) Refused(ctx context.Context, r Request, is Refusal) (why string, err error) {
	err = db.InTx(ctx, s.db, func(tx *gorm.DB) error {
		one, err := hold(tx, r.Machine, asBefore)
		if err != nil {
			return err
		}
		if one.Token != r.Token {
			return apierr.NotFound(notByThis)
		}
		last, err := one.lastEvent(tx)
		if err != nil {
			return err
		}
		// Where it has booted twice in a moment, the last that is written down is that somebody has
		// asked for it in between.
		just := []models.EventKind{models.EventBooted, models.EventToInstall, models.EventToStart}
		if why = is.why(cmp.Or(last.System, "what it was sent")); !slices.Contains(just, last.Kind) {
			return nil
		}
		s.log.WarnContext(ctx, "a machine could not start what it was told to", "machine", one.Name, "reason", why)
		install := one.running()
		if install == nil {
			install = one.install(last.At)
		}
		return one.stopped(tx, r, install, why)
	})
	return why, err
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
