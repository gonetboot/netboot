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

// listed is a network with those of its addresses that are in use.
type listed struct {
	network

	Addresses []address `json:"addresses"`
}

// GetNetworks is every network, by its addresses.
func (h *Handler) GetNetworks(c *gin.Context) {
	rows, err := h.networks.All(c.Request.Context())
	if err != nil {
		response.Fail(c, err)
		return
	}
	items := make([]listed, len(rows))
	for i := range rows {
		items[i] = listed{toNetwork(&rows[i].Network), make([]address, len(rows[i].Addresses))}
		for j := range rows[i].Addresses {
			items[i].Addresses[j] = toAddress(&rows[i].Addresses[j])
		}
	}
	response.Items(c, items)
}
