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
	"time"

	"github.com/gin-gonic/gin"

	"github.com/gonetboot/netboot/middlewares/response"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/networks"
	"github.com/gonetboot/netboot/services/states"
)

// detailed is a network with who has which of its addresses.
type detailed struct {
	network

	Addresses []holder `json:"addresses"`
}

type holder struct {
	address

	Machine  *states.Machine `json:"machine"`
	MAC      models.MAC      `json:"mac"`
	Hostname string          `json:"hostname"`

	// Of what was given out or set aside.
	LeaseID *uint64    `json:"lease_id"`
	Until   *time.Time `json:"until"`
}

func toHolder(row *networks.Address) holder {
	return holder{
		address: toAddress(row), Machine: row.Machine, MAC: row.MAC, Hostname: row.Hostname,
		LeaseID: orNone(row.LeaseID), Until: row.Until,
	}
}

// GetNetwork is one of them, with the machines that are on it.
func (h *Handler) GetNetwork(c *gin.Context) {
	id, ok := response.ID(c, "id")
	if !ok {
		return
	}
	row, err := h.networks.One(c.Request.Context(), id)
	if err != nil {
		response.Fail(c, err)
		return
	}
	one := detailed{toNetwork(&row.Network), make([]holder, len(row.Addresses))}
	for i := range row.Addresses {
		one.Addresses[i] = toHolder(&row.Addresses[i])
	}
	response.OK(c, one)
}
