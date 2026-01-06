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

// Package tokens is what somebody's scripts come with.
package tokens

import (
	"time"

	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/accounts"
)

// Handler answers for them.
type Handler struct{ accounts *accounts.Service }

// NewHandler makes one.
func NewHandler(service *accounts.Service) *Handler { return &Handler{accounts: service} }

// token is one, without what a script has to send.
type token struct {
	ID   uint64 `json:"id"`
	Name string `json:"name"`
	// Prefix is how it begins, by which its owner can tell which one a script has.
	Prefix     string      `json:"prefix"`
	Role       models.Role `json:"role"`
	CreatedAt  time.Time   `json:"created_at"`
	ExpiresAt  *time.Time  `json:"expires_at"`
	RevokedAt  *time.Time  `json:"revoked_at"`
	LastUsedAt *time.Time  `json:"last_used_at"`
}

func toToken(row *models.APIToken) token {
	return token{
		ID: row.ID, Name: row.Name, Prefix: row.Prefix, Role: row.Role, CreatedAt: row.CreatedAt,
		ExpiresAt: row.ExpiresAt, RevokedAt: row.RevokedAt, LastUsedAt: row.LastUsedAt,
	}
}
