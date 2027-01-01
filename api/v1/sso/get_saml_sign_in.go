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
	"crypto/rand"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/gonetboot/netboot/middlewares"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/signin"
)

// GetSAMLSignIn sends somebody to the SAML provider. Their browser is given something that only
// it can show when they are back.
func (h *Handler) GetSAMLSignIn(c *gin.Context) {
	if h.elsewhere(c, models.SourceSAML) {
		return
	}
	back, browser := wanted(c), rand.Text()
	address, err := h.ways.BeginSAML(c.Request.Context(), browser, c.ClientIP(), back)
	if err != nil {
		h.refuse(c, back, err)
		return
	}
	middlewares.SetPassing(c, samlCookie, browser, cookiePath, signin.Lasts)
	c.Redirect(http.StatusSeeOther, address)
}
