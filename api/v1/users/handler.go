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

// Package users is everybody who can sign in here, for those who say who can.
package users

import (
	"time"

	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/accounts"
)

// Handler answers for them.
type Handler struct{ accounts *accounts.Service }

// NewHandler makes one.
func NewHandler(service *accounts.Service) *Handler { return &Handler{accounts: service} }

type user struct {
	ID       uint64        `json:"id"`
	Username string        `json:"username"`
	FullName string        `json:"full_name"`
	Email    string        `json:"email"`
	Role     models.Role   `json:"role"`
	Source   models.Source `json:"source"`
	Disabled bool          `json:"disabled"`

	// LockedUntil is when an account is open again everywhere that too many wrong passwords have
	// locked. LockedFrom is the place that opens last, and nothing when that is wherever they
	// have never signed in from.
	LockedUntil *time.Time `json:"locked_until"`
	LockedFrom  string     `json:"locked_from"`

	MustChangePassword bool       `json:"must_change_password"`
	LastSignInAt       *time.Time `json:"last_sign_in_at"`
	CreatedAt          time.Time  `json:"created_at"`
}

func toUser(row *models.User) user {
	u := user{
		ID: row.ID, Username: row.Username, FullName: row.FullName, Email: row.Email, Role: row.Role,
		Source: row.Source, Disabled: row.Disabled, MustChangePassword: row.MustChangePassword,
		LastSignInAt: row.LastSignInAt, CreatedAt: row.CreatedAt,
	}
	now := time.Now()
	if row.Locked(now) {
		u.LockedUntil = row.LockedUntil
	}
	for _, place := range row.Places {
		if place.Locked(now) && (u.LockedUntil == nil || place.LockedUntil.After(*u.LockedUntil)) {
			u.LockedUntil, u.LockedFrom = place.LockedUntil, place.Address
		}
	}
	return u
}
