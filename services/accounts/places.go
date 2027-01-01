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

package accounts

import (
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/gonetboot/netboot/models"
)

// keepPlaces is how long a place is remembered that somebody has not signed in from again.
const keepPlaces = 90 * 24 * time.Hour

// counter is what wrong passwords in a row are counted by. There is one for every place that
// somebody has signed in from, and that of their account is for anywhere else. Each locks only
// what it counts: whoever guesses from afar would otherwise keep them out of where they are for
// as long as they like.
type counter struct {
	models.Lock
	place string // nothing for the account's own
	row   any    // where it is kept
}

// counterOf is the one for what comes to an account from an address.
func counterOf(tx *gorm.DB, user *models.User, from Client) (counter, error) {
	var places []models.Place
	err := tx.Where("user_id = ? AND address = ?", user.ID, neighbourhood(from.Address)).Limit(1).Find(&places).Error
	if err != nil {
		return counter{}, err
	}
	if len(places) == 0 {
		return counter{Lock: user.Lock, row: &models.User{ID: user.ID}}, nil
	}
	return counter{Lock: places[0].Lock, place: places[0].Address, row: &models.Place{ID: places[0].ID}}, nil
}

// set has it say how many there were, or that it is locked until then.
func (c counter) set(tx *gorm.DB, failed any, until *time.Time) error {
	return tx.Model(c.row).UpdateColumns(map[string]any{"failed_sign_ins": failed, "locked_until": until}).Error
}

// notePlace remembers where somebody has just signed in from. That is only of use where they
// have to know a password for it.
func notePlace(tx *gorm.DB, user *models.User, from Client, now time.Time) error {
	if from.Address == "" || (user.Source != models.SourceLocal && user.Source != models.SourceDirectory) {
		return nil
	}
	place := models.Place{UserID: user.ID, Address: neighbourhood(from.Address), LastUsedAt: now}
	return tx.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "user_id"}, {Name: "address"}},
		DoUpdates: clause.AssignmentColumns([]string{"last_used_at"}),
	}).Create(&place).Error
}
