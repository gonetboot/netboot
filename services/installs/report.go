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

	"gorm.io/gorm"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/db"
	"github.com/gonetboot/netboot/models"
)

// installing refuses whatever is only for a machine that is at it. An answer file can have a
// password in it, and nothing needs it before or after.
//
// A machine that was asked to install counts, even without having been given its boot script:
// it may have come by its installer in another way.
func (one *subject) installing() error {
	if one.running() != nil || (one.Asked() && one.entry != nil && one.entry.Installs()) {
		return nil
	}
	return apierr.NotFound("%s is not being installed.", one.Name)
}

// Installing refuses what a machine asks for that is not being installed.
func (s *Service) Installing(ctx context.Context, id uint64) error {
	one, err := find(s.db.WithContext(ctx), id)
	if err != nil {
		return err
	}
	return one.installing()
}

// Answer gives a machine the file that answers its installer, which write writes. From here
// on its disk is being written to.
func (s *Service) Answer(ctx context.Context, r Request, write func() (string, error)) (string, error) {
	if err := s.Installing(ctx, r.Machine); err != nil {
		return "", err
	}
	text, wrong := write()
	if r.Look || (wrong != nil && apierr.CodeOf(wrong) == "") {
		return text, wrong
	}
	if wrong != nil {
		if err := s.Stopped(ctx, r, apierr.Message(wrong)); err != nil {
			return "", err
		}
		return "", wrong
	}

	err := s.report(ctx, r, func(tx *gorm.DB, one *subject, install *models.Install) error {
		if install.AnsweredAt != nil {
			return nil // it asks as often as it needs to
		}
		now := db.Now()
		install.AnsweredAt = &now
		return one.write(tx, install, models.Event{Kind: models.EventStarted, Address: r.From, System: install.System})
	})
	return text, err
}

// Finished is an installer that says it is done, and what it installed onto if it knows.
func (s *Service) Finished(ctx context.Context, r Request, onto string) error {
	return s.report(ctx, r, func(tx *gorm.DB, one *subject, install *models.Install) error {
		now := db.Now()
		took := now.Sub(install.StartedAt)
		install.EndedAt, install.Outcome, install.Reason = &now, models.OutcomeFinished, ""
		// The address of its answer file has been read by an installer, and goes with it.
		if err := one.toOwnDisk(tx, map[string]any{"token": NewToken()}); err != nil {
			return err
		}
		s.log.InfoContext(ctx, "a machine finished installing", "machine", one.Name, "system", install.System, "seconds", seconds(took))
		return one.write(tx, install, models.Event{
			Kind: models.EventFinished, Address: r.From, System: install.System, Detail: sentence(onto), Seconds: seconds(took),
		})
	})
}

// Stopped is an installer that says it could not go on, and why if it knows.
//
// What it does when anything fails says so without knowing why, after what has failed has
// said it. That must not take the place of the one thing that helps.
func (s *Service) Stopped(ctx context.Context, r Request, reason string) error {
	reason = sentence(reason)
	return s.report(ctx, r, func(tx *gorm.DB, one *subject, install *models.Install) error {
		if install.Outcome == models.OutcomeStopped && (reason == "" || reason == install.Reason) {
			return nil
		}
		s.log.WarnContext(ctx, "a machine stopped installing", "machine", one.Name, "reason", reason)
		return one.stopped(tx, r, install, reason)
	})
}

// stopped ends an install that did not go well.
func (one *subject) stopped(tx *gorm.DB, r Request, install *models.Install, reason string) error {
	if install.EndedAt == nil {
		now := db.Now()
		install.EndedAt = &now
	}
	install.Outcome, install.Reason = models.OutcomeStopped, reason
	if err := one.toOwnDisk(tx, map[string]any{}); err != nil {
		return err
	}
	return one.write(tx, install, models.Event{Kind: models.EventStopped, Address: r.From, System: install.System, Detail: reason})
}

// report has something written down about the install that a machine is at. One that stopped
// can still be reported about: an installer may say why later on, and may even finish.
func (s *Service) report(ctx context.Context, r Request, write func(*gorm.DB, *subject, *models.Install) error) error {
	return db.InTx(ctx, s.db, func(tx *gorm.DB) error {
		now := db.Now()
		one, err := hold(tx, r.Machine, "last_boot_at", gorm.Expr("last_boot_at"))
		if err != nil {
			return err
		}
		if one.last != nil && one.last.Outcome == models.OutcomeStopped && !one.Asked() {
			return write(tx, one, one.last)
		}
		if err := one.installing(); err != nil {
			return err
		}
		install := one.running()
		if install == nil {
			install = one.install(now)
		}
		return write(tx, one, install)
	})
}
