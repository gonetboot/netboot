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

package machines

import (
	"github.com/gin-gonic/gin"

	"github.com/gonetboot/netboot/middlewares/response"
)

// PostOwnDisk has machines boot from their own disks. Those that install already go on.
func (h *Handler) PostOwnDisk(c *gin.Context) {
	var req idsRequest
	if !picked(c, &req, &req.IDs) {
		return
	}
	if err := h.installs.OwnDisk(c.Request.Context(), req.IDs...); err != nil {
		response.Fail(c, err)
		return
	}
	response.NoContent(c)
}
