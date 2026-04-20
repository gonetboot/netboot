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

// Package models is the rows of the database. What is done with them is in services, and what
// of them a client is shown is in api.
package models

import "time"

// Source is who looks after somebody's password.
type Source string

// The sources.
const (
	SourceLocal     Source = "local" // this server
	SourceDirectory Source = "directory"
	SourceOIDC      Source = "oidc"
	SourceSAML      Source = "saml"
)

// User is somebody who can sign in.
type User struct {
	ID uint64 `gorm:"column:id;primaryKey"`

	// Username is in lower case, so that nobody has two accounts by writing it differently.
	Username string `gorm:"column:username;size:255;not null;uniqueIndex:uidx_users_username"`
	FullName string `gorm:"column:full_name;size:255;not null"`
	Email    string `gorm:"column:email;size:255;not null"`
	Role     Role   `gorm:"column:role;not null"`
	Source   Source `gorm:"column:source;size:16;not null;uniqueIndex:uidx_users_subject,priority:1"`

	// Subject is whom another source means by them, for good: a digest of what it knows them by,
	// because that can be longer than an index holds. People of this server have none, and no two
	// of those are the same to an index.
	Subject *string `gorm:"column:subject;size:64;uniqueIndex:uidx_users_subject,priority:2"`

	// PasswordHash is empty where another source looks after the password.
	PasswordHash string `gorm:"column:password_hash;size:255;not null"`
	// MustChangePassword is so while the password is one that somebody else chose.
	MustChangePassword bool `gorm:"column:must_change_password;not null"`

	// Disabled keeps somebody out without forgetting them.
	Disabled bool `gorm:"column:disabled;not null"`

	// FailedSignIns counts wrong passwords in a row. Enough of them lock the account for a
	// while.
	FailedSignIns int        `gorm:"column:failed_sign_ins;not null"`
	LockedUntil   *time.Time `gorm:"column:locked_until"`

	LastSignInAt *time.Time `gorm:"column:last_sign_in_at"`
	CreatedAt    time.Time  `gorm:"column:created_at;not null"`
	UpdatedAt    time.Time  `gorm:"column:updated_at;not null"`
}

// TableName is the name of the table.
func (User) TableName() string { return "users" }

// Locked reports whether somebody is locked out, after too many wrong passwords.
func (u User) Locked(now time.Time) bool { return u.LockedUntil != nil && u.LockedUntil.After(now) }
