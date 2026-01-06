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

// Session is a browser that somebody is signed in with.
type Session struct {
	ID     uint64 `gorm:"column:id;primaryKey"`
	UserID uint64 `gorm:"column:user_id;not null;index:idx_sessions_user_id"`
	User   User   `gorm:"foreignKey:UserID;constraint:OnDelete:CASCADE"`

	// Digest is of the token that the browser sends, which is itself kept nowhere.
	Digest string `gorm:"column:digest;size:64;not null;uniqueIndex:uidx_sessions_digest"`

	// Remembered is so when they asked to stay signed in, and the browser may then go unused
	// for as long as it likes.
	Remembered bool `gorm:"column:remembered;not null"`

	// What the browser says it is, and where it is, by which they know it again.
	Browser string `gorm:"column:browser;size:512;not null"`
	Address string `gorm:"column:address;size:45;not null"`

	CreatedAt  time.Time `gorm:"column:created_at;not null"`
	LastSeenAt time.Time `gorm:"column:last_seen_at;not null"`
	ExpiresAt  time.Time `gorm:"column:expires_at;not null;index:idx_sessions_expires_at"`
}

// TableName is the name of the table.
func (Session) TableName() string { return "sessions" }
