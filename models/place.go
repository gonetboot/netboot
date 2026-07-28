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

package models

import "time"

// Place is where somebody has signed in from with their password. Wrong passwords from there are
// counted there, and those from anywhere else at the account, so that nobody can lock them out
// of where they are without being there.
type Place struct {
	ID     uint64 `gorm:"column:id;primaryKey"`
	UserID uint64 `gorm:"column:user_id;not null;uniqueIndex:uidx_places_user_id_address,priority:1"`

	// Address is what counts as one, which in IPv6 is a whole network.
	Address string `gorm:"column:address;size:45;not null;uniqueIndex:uidx_places_user_id_address,priority:2"`

	Lock

	LastUsedAt time.Time `gorm:"column:last_used_at;not null;index:idx_places_last_used_at"`
}

// TableName is the name of the table.
func (Place) TableName() string { return "places" }

// Lock counts wrong passwords in a row. Enough of them, and none is taken for a while.
type Lock struct {
	FailedSignIns int        `gorm:"column:failed_sign_ins;not null"`
	LockedUntil   *time.Time `gorm:"column:locked_until"`
}

// Locked reports whether that is so now.
func (l Lock) Locked(now time.Time) bool { return l.LockedUntil != nil && l.LockedUntil.After(now) }
