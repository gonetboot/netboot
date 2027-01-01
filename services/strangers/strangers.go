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

// Package strangers is the machines that asked to boot and that nobody has added. Each is
// known by its MAC and by where it asked from, and is there to be added without anybody
// having to read a label at the back of a rack.
//
// Whoever is on the network can ask, with any MAC. So there is a bound on how many are kept,
// and on how much is written down about them.
package strangers

import (
	"context"
	"log/slog"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/db"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/history"
	"github.com/gonetboot/netboot/services/logbook"
)

const (
	// most is how many are kept, of which those stay that asked last, and how many are written
	// into the history in an hour.
	most = 500
	// oneBoot is how long all that a machine asks for while it starts belongs together: its
	// address, its bootloader and its boot script.
	oneBoot = 2 * time.Minute
	// quiet is how long one is not in the history again that keeps on asking.
	quiet = time.Hour
)

// Service keeps them.
type Service struct {
	db  *gorm.DB
	log *slog.Logger
}

// New makes one.
func New(gdb *gorm.DB, log *slog.Logger) *Service {
	return &Service{db: gdb, log: logbook.Boots(log)}
}

// All is those that are kept, the last to ask first.
func (s *Service) All(ctx context.Context) ([]models.Stranger, error) {
	var all []models.Stranger
	err := s.db.WithContext(ctx).Order("last_at DESC, mac").Find(&all).Error
	return all, err
}

// Note writes down that one asked, from an address if it has one by then.
func (s *Service) Note(ctx context.Context, mac models.MAC, from models.IP) error {
	begins := true // and does not go on with what it began a moment ago
	err := db.InTx(ctx, s.db, func(tx *gorm.DB) error {
		now := db.Now()
		var known []models.Stranger
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("mac = ?", mac).Find(&known).Error; err != nil {
			return err
		}
		if len(known) == 0 {
			return s.add(tx, models.Stranger{MAC: mac, Address: from, Times: 1, FirstAt: now, LastAt: now})
		}

		one := known[0]
		since := now.Sub(one.LastAt)
		begins, one.LastAt = since > oneBoot, now
		if from.IsValid() {
			one.Address = from
		}
		if begins {
			one.Times++
		}
		if err := tx.Save(&one).Error; err != nil || since <= quiet {
			return err
		}
		return tell(tx, one)
	})
	if err == nil && begins {
		s.log.InfoContext(ctx, "a machine that nobody has added asked to boot", "mac", mac)
	}
	return err
}

func (s *Service) add(tx *gorm.DB, one models.Stranger) error {
	// Two servers can hear the same one at once.
	added := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&one)
	if added.Error != nil || added.RowsAffected == 0 {
		return added.Error
	}

	// All but the last so many go, which is mostly none.
	var last []models.Stranger
	if err := tx.Select("last_at").Order("last_at DESC").Offset(most - 1).Limit(1).Find(&last).Error; err != nil {
		return err
	}
	if len(last) > 0 {
		if err := tx.Where("last_at < ?", last[0].LastAt).Delete(&models.Stranger{}).Error; err != nil {
			return err
		}
	}
	return tell(tx, one)
}

// tell has it in the history, unless that is full of them.
func tell(tx *gorm.DB, one models.Stranger) error {
	var lately int64
	err := tx.Model(&models.Event{}).Where("happened_at > ? AND kind = ?", one.LastAt.Add(-quiet), models.EventStranger).Count(&lately).Error
	if err != nil || lately >= most {
		return err
	}
	return history.Write(tx, models.Event{Kind: models.EventStranger, MAC: one.MAC, Address: one.Address})
}

// Forget takes one off the list. It is there again as soon as it asks again.
func (s *Service) Forget(ctx context.Context, mac models.MAC) error {
	gone := s.db.WithContext(ctx).Where("mac = ?", mac).Delete(&models.Stranger{})
	if gone.Error == nil && gone.RowsAffected == 0 {
		return apierr.NotFound("%s is not among the machines that asked to boot.", mac)
	}
	if gone.Error == nil {
		s.log.InfoContext(ctx, "a machine that nobody has added was taken off the list", "mac", mac)
	}
	return gone.Error
}

// Added takes those off the list that somebody adds, in the transaction that adds them.
func Added(tx *gorm.DB, macs ...models.MAC) error {
	return tx.Where("mac IN ?", macs).Delete(&models.Stranger{}).Error
}
