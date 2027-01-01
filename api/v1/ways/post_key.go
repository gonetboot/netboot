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

package ways

import (
	"github.com/gin-gonic/gin"

	"github.com/gonetboot/netboot/middlewares/response"
	"github.com/gonetboot/netboot/models"
)

type keyRequest struct {
	// Address is whom the certificate is for, if not for the address in the settings.
	Address string `json:"address"`
	// Replaces is the digest of the certificate that there is. Without it a key is only made
	// when there is none.
	Replaces string `json:"replaces"`
}

// PostKey makes what this server signs with for SAML. Nobody is sent the key itself.
func (h *Handler) PostKey(c *gin.Context) {
	var req keyRequest
	if !response.Bind(c, &req) {
		return
	}
	if req.Address == "" {
		req.Address = h.address(c)
	}
	if err := h.ways.MakeKey(c.Request.Context(), req.Address, req.Replaces); err != nil {
		response.Fail(c, err)
		return
	}
	h.send(c, models.SourceSAML)
}
