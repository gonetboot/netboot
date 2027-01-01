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

// Package auth is signing in and out, and who somebody is here.
package auth

import (
	"time"

	"github.com/gin-gonic/gin"

	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/accounts"
	"github.com/gonetboot/netboot/services/ways"
)

// Handler answers for it.
type Handler struct {
	accounts *accounts.Service
	ways     *ways.Service
}

// NewHandler makes one.
func NewHandler(service *accounts.Service, others *ways.Service) *Handler {
	return &Handler{accounts: service, ways: others}
}

// me is who somebody is here.
type me struct {
	ID       uint64 `json:"id"`
	Username string `json:"username"`
	FullName string `json:"full_name"`
	Email    string `json:"email"`

	// Role is what they may do with what they came with: a token may do less than its owner.
	Role   models.Role   `json:"role"`
	Source models.Source `json:"source"`

	// InPerson is so for a browser that is signed in, and not for a token.
	InPerson           bool      `json:"in_person"`
	MustChangePassword bool      `json:"must_change_password"`
	CreatedAt          time.Time `json:"created_at"`
}

func toMe(who *accounts.Caller) me {
	return me{
		ID: who.User.ID, Username: who.User.Username, FullName: who.User.FullName, Email: who.User.Email,
		Role: who.Role, Source: who.User.Source,
		InPerson: who.InPerson(), MustChangePassword: who.User.MustChangePassword, CreatedAt: who.User.CreatedAt,
	}
}

// clientOf is where a request is from.
func clientOf(c *gin.Context) accounts.Client {
	return accounts.Client{Address: c.ClientIP(), Browser: c.Request.UserAgent()}
}
