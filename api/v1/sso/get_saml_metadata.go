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
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/gonetboot/netboot/middlewares/response"
	"github.com/gonetboot/netboot/services/signin/saml"
)

// GetSAMLMetadata is what a SAML provider has to know of this server, where it looks for that by
// itself. There is nothing in it that anybody could not know.
func (h *Handler) GetSAMLMetadata(c *gin.Context) {
	metadata, err := h.ways.Metadata()
	if err != nil {
		response.Fail(c, err)
		return
	}
	c.Data(http.StatusOK, saml.MetadataType, metadata)
}
