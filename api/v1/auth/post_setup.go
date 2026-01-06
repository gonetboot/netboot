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

package auth

import (
	"github.com/gin-gonic/gin"

	"github.com/gonetboot/netboot/middlewares"
	"github.com/gonetboot/netboot/middlewares/response"
)

type setupRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

// PostSetup makes the first account, and signs them in.
func (h *Handler) PostSetup(c *gin.Context) {
	var req setupRequest
	if !response.Bind(c, &req) {
		return
	}
	signed, err := h.accounts.MakeFirst(c.Request.Context(), req.Username, req.Password, clientOf(c))
	if err != nil {
		response.Fail(c, err)
		return
	}
	middlewares.SetSession(c, signed)
	response.Created(c, toMe(&signed.Caller))
}
