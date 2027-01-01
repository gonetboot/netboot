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

// Package installs follows machines from being asked to install something until they start
// from their own disks.
//
// A machine says nothing of itself but by what it asks for: its boot script, its answer file,
// and the address that its answer file has it fetch when it is done or could not go on. So
// each of these is an answer to give and a step to write down, and what a machine is told
// next follows from the steps before. One rule is behind all of it. Whatever ends an install,
// well or not, sends the machine to its own disk until somebody asks for another. So nothing
// is ever wiped twice because of something that went wrong at night.
package installs

import (
	"context"
	"log/slog"
	"strings"
	"time"
	"unicode"

	"gorm.io/gorm"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/db"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/answers"
	"github.com/gonetboot/netboot/services/history"
	"github.com/gonetboot/netboot/services/logbook"
)

// Service follows them.
type Service struct {
	db  *gorm.DB
	log *slog.Logger
}

// New makes one.
func New(gdb *gorm.DB, log *slog.Logger) *Service {
	return &Service{db: gdb, log: logbook.Boots(log)}
}

// subject is a machine with all that decides what becomes of it.
type subject struct {
	models.Machine
	entry *models.BootEntry // what it is set to boot, if anything
	file  answers.Chosen    // what answers the installer of that
	last  *models.Install   // its newest one, if any
}

func subjectOf(machine models.Machine, last *models.Install) *subject {
	entry := machine.Boots()
	return &subject{Machine: machine, entry: entry, file: answers.For(&machine, entry), last: last}
}

func find(tx *gorm.DB, id uint64) (*subject, error) {
	var machine models.Machine
	if err := answers.With(tx).Take(&machine, id).Error; err != nil {
		if db.IsNotFound(err) {
			return nil, apierr.NotFound("This machine is not here.")
		}
		return nil, err
	}
	var last []models.Install
	if err := tx.Where("machine_id = ?", id).Order("id DESC").Limit(1).Find(&last).Error; err != nil {
		return nil, err
	}
	if len(last) > 0 {
		return subjectOf(machine, &last[0]), nil
	}
	return subjectOf(machine, nil), nil
}

// hold reads a machine to change what is written down about it. Its row is written to first,
// so that whatever else is said by it or about it at the same moment has to wait. That is when it
// has booted last, or asBefore for whatever is no boot.
func hold(tx *gorm.DB, id uint64, lastBoot any) (*subject, error) {
	if err := tx.Model(&models.Machine{}).Where("id = ?", id).UpdateColumn("last_boot_at", lastBoot).Error; err != nil {
		return nil, err
	}
	return find(tx, id)
}

var asBefore = gorm.Expr("last_boot_at")

// running is its install that goes on, if one does.
func (one *subject) running() *models.Install {
	if one.last == nil || one.last.Outcome != models.OutcomeNone {
		return nil
	}
	return one.last
}

// ByMAC is the machine that has a card with this address, which is all that one can say of
// itself before it has booted.
func (s *Service) ByMAC(ctx context.Context, mac models.MAC) (*models.Machine, error) {
	cards := s.db.Model(&models.Interface{}).Select("machine_id").Where("mac = ?", mac)
	return s.by(ctx, "id = (?)", cards, "No machine here has the address "+string(mac)+".")
}

// ByToken is the machine that a token was given to.
func (s *Service) ByToken(ctx context.Context, token string) (*models.Machine, error) {
	return s.by(ctx, "token = ?", token, notByThis)
}

const notByThis = "No machine has this address, or not any more."

func (s *Service) by(ctx context.Context, what string, value any, otherwise string) (*models.Machine, error) {
	var machine models.Machine
	if err := s.db.WithContext(ctx).Where(what, value).Take(&machine).Error; err != nil {
		if db.IsNotFound(err) {
			return nil, apierr.NotFound("%s", otherwise)
		}
		return nil, err
	}
	return &machine, nil
}

// write saves what became of a machine and of its install, and has it in the history.
func (one *subject) write(tx *gorm.DB, install *models.Install, event models.Event) error {
	if install != nil {
		if err := tx.Omit("Machine", "BootEntry").Save(install).Error; err != nil {
			return err
		}
	}
	event.MachineID = &one.ID
	return history.Write(tx, event)
}

// toOwnDisk is what a machine is told from now on.
func (one *subject) toOwnDisk(tx *gorm.DB, columns map[string]any) error {
	columns["next_boot"] = models.BootOwnDisk
	return tx.Model(&models.Machine{}).Where("id = ?", one.ID).UpdateColumns(columns).Error
}

// longestReason is how much is kept of what an installer says.
const longestReason = 500

// sentence is what a machine says, for people to read. It can be any bytes at all.
func sentence(said string) string {
	said = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, strings.ToValidUTF8(said, "\uFFFD"))
	said = strings.Join(strings.Fields(said), " ")
	if len(said) > longestReason {
		said = strings.ToValidUTF8(said[:longestReason], "") + "…"
	}
	return said
}

func seconds(d time.Duration) int { return int(d.Round(time.Second).Seconds()) }
