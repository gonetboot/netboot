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
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/gonetboot/netboot/middlewares/response"
	"github.com/gonetboot/netboot/services/signin/saml"
)

// GetMetadata is a file with all that a SAML provider has to know of this server, for the
// address and the name that are on the page. It can be had before anything is saved.
func (h *Handler) GetMetadata(c *gin.Context) {
	metadata, err := h.ways.MetadataFor(c.Query("address"), c.Query("entity_id"))
	if err != nil {
		response.Fail(c, err)
		return
	}
	c.Header("Content-Disposition", `attachment; filename="netboot-metadata.xml"`)
	c.Data(http.StatusOK, saml.MetadataType, metadata)
}
