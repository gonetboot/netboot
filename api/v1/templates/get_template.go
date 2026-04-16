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

package templates

import (
	"github.com/gin-gonic/gin"

	"github.com/gonetboot/netboot/middlewares/response"
)

// GetTemplate is one of them, whole.
func (h *Handler) GetTemplate(c *gin.Context) {
	id, ok := response.ID(c, "id")
	if !ok {
		return
	}
	row, err := h.templates.Get(c.Request.Context(), id)
	if err != nil {
		response.Fail(c, err)
		return
	}
	fleet, err := h.machines.All(c.Request.Context())
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, toTemplate(row, fleet))
}
