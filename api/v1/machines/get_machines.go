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
	"github.com/gonetboot/netboot/services/states"
)

// all is every machine, and every group that one can be in.
type all struct {
	Items  []listed      `json:"items"`
	Groups []listedGroup `json:"groups"`
}

// listed is what a list says of a machine.
type listed struct {
	states.Machine
	// MAC and Address are those of the interface that it boots over.
	MAC     models.MAC `json:"mac"`
	Address models.IP  `json:"address"`
}

// named is something that a machine goes with.
type named struct {
	ID   uint64 `json:"id"`
	Name string `json:"name"`
}

type listedGroup struct {
	named
	// BootEntry is what its machines boot that name nothing themselves, and Template their answer
	// file in place of the one that the entry has. Paused sends all of them to their own disks.
	BootEntry *pictured `json:"boot_entry"`
	Template  *template `json:"template"`
	Paused    bool      `json:"paused"`
}

type template struct {
	named
	Format models.Format `json:"format"`
}

type pictured struct {
	named
	Icon string `json:"icon"`
}

// GetMachines is every machine by name, in one answer: a page has a place for each of them,
// and says how many are doing what.
func (h *Handler) GetMachines(c *gin.Context) {
	rows, groups, err := h.machines.All(c.Request.Context())
	if err != nil {
		response.Fail(c, err)
		return
	}
	body := all{Items: make([]listed, len(rows)), Groups: make([]listedGroup, len(groups))}
	for i, row := range rows {
		body.Items[i] = listed(row)
	}
	for i, row := range groups {
		body.Groups[i] = listedGroup{ID: row.ID, Name: row.Name, Paused: row.Paused}
		if entry := row.BootEntry; entry != nil {
			body.Groups[i].BootEntry = &pictured{ID: entry.ID, Name: entry.Name, Icon: entry.Icon}
		}
		if file := row.Template; file != nil {
			body.Groups[i].Template = &template{ID: file.ID, Name: file.Name, Format: file.Format}
		}
	}
	response.OK(c, body)
}
