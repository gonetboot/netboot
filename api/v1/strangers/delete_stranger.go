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

package strangers

import (
	"github.com/gin-gonic/gin"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/middlewares/response"
	"github.com/gonetboot/netboot/models"
)

// DeleteStranger takes one off the list. It is there again as soon as it asks again.
func (h *Handler) DeleteStranger(c *gin.Context) {
	mac, err := models.ParseMAC(c.Param("mac"))
	if err != nil {
		response.Fail(c, apierr.BadRequest("%q is no MAC, such as 52:54:00:4a:10:0b.", c.Param("mac")))
		return
	}
	if err := h.strangers.Forget(c.Request.Context(), mac); err != nil {
		response.Fail(c, err)
		return
	}
	response.NoContent(c)
}
