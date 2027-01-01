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

package users

import (
	"github.com/gin-gonic/gin"

	"github.com/gonetboot/netboot/middlewares/response"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/accounts"
)

type userRequest struct {
	Username string      `json:"username"`
	FullName string      `json:"full_name"`
	Email    string      `json:"email"`
	Role     models.Role `json:"role"`
	// Password is for the first time they sign in, when they choose their own.
	Password string `json:"password"`
	// Source is where they have their password: local, which is here, or directory, which then
	// says everything but the username.
	Source models.Source `json:"source"`
}

// PostUser makes an account.
func (h *Handler) PostUser(c *gin.Context) {
	var req userRequest
	if !response.Bind(c, &req) {
		return
	}
	row, err := h.accounts.AddUser(c.Request.Context(), accounts.NewUser(req))
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.Created(c, toUser(row))
}
