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
	"github.com/gonetboot/netboot/services/networks"
)

// changeRequest is what is to be different. What is left out stays as it is.
type changeRequest struct {
	Name        *string   `json:"name"`
	Comment     *string   `json:"comment"`
	Subnet      *string   `json:"subnet"`
	Gateway     *string   `json:"gateway"`
	NameServers *[]string `json:"name_servers"`
	Domain      *string   `json:"domain"`
	MTU         *int      `json:"mtu"`
	RangeFrom   *string   `json:"range_from"`
	RangeTo     *string   `json:"range_to"`
}

// PatchNetwork changes a network.
func (h *Handler) PatchNetwork(c *gin.Context) {
	id, ok := response.ID(c, "id")
	if !ok {
		return
	}
	var req changeRequest
	if !response.Bind(c, &req) {
		return
	}
	row, err := h.networks.Change(c.Request.Context(), id, networks.Change(req))
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, toNetwork(row))
}
