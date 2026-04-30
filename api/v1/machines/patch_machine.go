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

	"github.com/gonetboot/netboot/middlewares"
	"github.com/gonetboot/netboot/middlewares/response"
)

// PatchMachine changes one.
func (h *Handler) PatchMachine(c *gin.Context) {
	id, ok := response.ID(c, "id")
	if !ok {
		return
	}
	var req machineRequest
	if !response.Bind(c, &req) {
		return
	}
	row, err := h.machines.Change(c.Request.Context(), id, req.change())
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, toMachine(row, middlewares.SeesSecrets(c)))
}
