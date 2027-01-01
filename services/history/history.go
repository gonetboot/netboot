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

// Package history is what happened to machines: what each of them asked for, how its installs
// went, and what people had it do. It is written down where a thing happens and in the same
// transaction, so that neither is there without the other.
package history

import (
	"context"
	"fmt"
	"time"

	"gorm.io/gorm"

	"github.com/gonetboot/netboot/db"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/actor"
)

// Again is how soon something that happens again is still the same. Firmware and installers
// ask several times for what they need once, and that would hide what happened next.
const Again = 30 * time.Second

// Write adds what happened, done by whoever the context of tx is for.
func Write(tx *gorm.DB, event models.Event) error {
	event.At, event.Person = db.Now(), actor.From(tx.Statement.Context).User

	of := map[string]any{"mac": event.MAC}
	if event.MachineID != nil {
		of = map[string]any{"machine_id": *event.MachineID}
	}
	again := tx.Where(of).Where("happened_at > ? AND kind = ? AND person = ? AND system_name = ? AND detail = ?",
		event.At.Add(-Again), event.Kind, event.Person, event.System, event.Detail)
	if event.Person != "" {
		// Somebody can change their mind and change it back, and what they said last is what holds.
		again = again.Where("id = (?)", tx.Model(&models.Event{}).Where(of).Select("MAX(id)"))
	}
	var same []models.Event
	if err := again.Select("id").Limit(1).Find(&same).Error; err != nil || len(same) > 0 {
		return err
	}
	return tx.Omit("Machine").Create(&event).Error
}

// KeptFor is how long it is kept. How installs went is kept for good, in a table of its own.
const KeptFor = 90 * 24 * time.Hour

// Prune forgets what is older than that.
func (s *Service) Prune(ctx context.Context) error {
	if err := s.db.WithContext(ctx).Where("happened_at < ?", db.Now().Add(-KeptFor)).Delete(&models.Event{}).Error; err != nil {
		return fmt.Errorf("forget what happened long ago: %w", err)
	}
	return nil
}
