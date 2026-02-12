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

package networks

import (
	"github.com/gin-gonic/gin"

	"github.com/gonetboot/netboot/middlewares/response"
)

// DeleteLease has an address given out again that was set aside.
func (h *Handler) DeleteLease(c *gin.Context) {
	id, ok := response.ID(c, "id")
	if !ok {
		return
	}
	lease, ok := response.ID(c, "lease_id")
	if !ok {
		return
	}
	if err := h.networks.PutBack(c.Request.Context(), id, lease); err != nil {
		response.Fail(c, err)
		return
	}
	response.NoContent(c)
}
