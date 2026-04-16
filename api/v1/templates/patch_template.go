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

// PatchTemplate changes one.
func (h *Handler) PatchTemplate(c *gin.Context) {
	id, ok := response.ID(c, "id")
	if !ok {
		return
	}
	var req templateRequest
	if !response.Bind(c, &req) {
		return
	}
	// Who is sent it is looked up first: once it is saved, nothing may fail any more.
	fleet, err := h.machines.All(c.Request.Context())
	if err != nil {
		response.Fail(c, err)
		return
	}
	row, err := h.templates.Change(c.Request.Context(), id, req.change())
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, toTemplate(row, fleet))
}
