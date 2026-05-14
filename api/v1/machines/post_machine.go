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
	"github.com/gonetboot/netboot/models"
)

// added is what somebody who adds a machine did not know before: its number, and what it was
// given that they left open.
type added struct {
	named
	MAC     models.MAC `json:"mac"`
	Address models.IP  `json:"address"`
}

func toAdded(row *models.Machine) added {
	a := added{ID: row.ID, Name: row.Name}
	for _, card := range row.Interfaces {
		if card.Primary {
			a.MAC, a.Address = card.MAC, card.Address
		}
	}
	return a
}

// PostMachine adds one, which boots what there is for it to boot when it next asks.
func (h *Handler) PostMachine(c *gin.Context) {
	var req machineRequest
	if !response.Bind(c, &req) {
		return
	}
	row, err := h.machines.Add(c.Request.Context(), req.change())
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.Created(c, toAdded(row))
}
