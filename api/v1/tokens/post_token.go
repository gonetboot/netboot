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

package tokens

import (
	"time"

	"github.com/gin-gonic/gin"

	"github.com/gonetboot/netboot/middlewares"
	"github.com/gonetboot/netboot/middlewares/response"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/accounts"
)

type tokenRequest struct {
	Name string      `json:"name"`
	Role models.Role `json:"role"`
	// ExpiresAt is nothing for one that works until it is revoked.
	ExpiresAt *time.Time `json:"expires_at"`
}

type tokenMade struct {
	token
	// Token is what a script has to send. It is said here and never again.
	Token string `json:"token"`
}

// PostToken makes one for whoever asks.
func (h *Handler) PostToken(c *gin.Context) {
	var req tokenRequest
	if !response.Bind(c, &req) {
		return
	}
	credential, row, err := h.accounts.MakeToken(c.Request.Context(), middlewares.Caller(c), accounts.NewToken(req))
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.Created(c, tokenMade{token: toToken(row), Token: credential})
}
