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

// APIToken lets a script in as somebody, without their password.
type APIToken struct {
	ID     uint64 `gorm:"column:id;primaryKey"`
	UserID uint64 `gorm:"column:user_id;not null;index:idx_api_tokens_user_id"`
	User   User   `gorm:"foreignKey:UserID;constraint:OnDelete:CASCADE"`

	Name string `gorm:"column:name;size:255;not null"`

	// Digest is of the token, which is shown once and kept nowhere. Prefix is how it begins,
	// by which its owner can tell which one a script has.
	Digest string `gorm:"column:digest;size:64;not null;uniqueIndex:uidx_api_tokens_digest"`
	Prefix string `gorm:"column:prefix;size:16;not null"`

	// Role is the most the token may do, and never more than its owner may.
	Role Role `gorm:"column:role;not null"`

	CreatedAt  time.Time  `gorm:"column:created_at;not null"`
	ExpiresAt  *time.Time `gorm:"column:expires_at"`
	RevokedAt  *time.Time `gorm:"column:revoked_at"`
	LastUsedAt *time.Time `gorm:"column:last_used_at"`
}

// TableName is the name of the table.
func (APIToken) TableName() string { return "api_tokens" }

// Works reports whether the token still lets anybody in.
func (t APIToken) Works(now time.Time) bool {
	return t.RevokedAt == nil && (t.ExpiresAt == nil || t.ExpiresAt.After(now))
}
