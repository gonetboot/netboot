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

package sso

import (
	"github.com/gin-gonic/gin"

	"github.com/gonetboot/netboot/middlewares"
)

// GetOIDCCallback is where somebody comes back to from the OpenID Connect provider. What their
// browser has kept, it keeps: it is of no more use, and may be that of a sign-in begun since.
func (h *Handler) GetOIDCCallback(c *gin.Context) {
	who, back, err := h.ways.FinishOIDC(c.Request.Context(), middlewares.Passing(c, oidcCookie), c.ClientIP(), c.Request.URL.Query())
	if err != nil {
		h.refuse(c, back, err)
		return
	}
	middlewares.ClearPassing(c, oidcCookie, cookiePath)
	h.letIn(c, who, back)
}
