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

package overview

import (
	"github.com/gin-gonic/gin"

	"github.com/gonetboot/netboot/middlewares/response"
)

// strangersShown is how many are told of those that asked to boot and that nobody has added.
const strangersShown = 3

// GetOverview is what goes on, who needs somebody, and the machines in their groups.
func (h *Handler) GetOverview(c *gin.Context) {
	all, err := h.overview.Overview(c.Request.Context())
	if err != nil {
		response.Fail(c, err)
		return
	}
	body := everything{
		Machines:   all.Machines,
		Installing: toSome(all.Installing), Needing: toSome(all.Needing), Alone: toSome(all.Alone),
		Groups: make([]group, len(all.Groups)), LastInstalled: all.Last,
		Strangers: strangers{Count: len(all.Strangers), Items: []stranger{}},
		Begun:     all.Begun, CanBoot: all.CanBoot,
	}
	for i, one := range all.Groups {
		body.Groups[i] = group{ID: one.ID, Name: one.Name, Paused: one.Paused, some: toSome(one.Some), Installed: one.Installed}
		if one.BootEntry != nil {
			body.Groups[i].BootEntry = &bootEntry{ID: one.BootEntry.ID, Name: one.BootEntry.Name, Icon: one.BootEntry.Icon}
		}
	}
	for _, one := range all.Strangers[:min(len(all.Strangers), strangersShown)] {
		body.Strangers.Items = append(body.Strangers.Items, stranger(one))
	}
	response.OK(c, body)
}
