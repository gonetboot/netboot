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

	"github.com/gonetboot/netboot/middlewares"
	"github.com/gonetboot/netboot/middlewares/response"
	"github.com/gonetboot/netboot/services/listeners"
	"github.com/gonetboot/netboot/services/settings"
)

// GetStatus is how many there are of everything, whether what machines need of this server
// runs, and who asks. HTTP does, or nobody would have this answer, unless machines have a port
// for themselves.
func (h *Handler) GetStatus(c *gin.Context) {
	ctx := c.Request.Context()
	n, err := h.overview.Counts(ctx)
	if err != nil {
		response.Fail(c, err)
		return
	}
	who := middlewares.Caller(c)
	runs := h.boot.Running()
	body := status{
		Me:     me{ID: who.User.ID, Role: who.Role},
		Counts: counts(*n),
		HTTP:   service{Status: listeners.Listening, Ports: []int{h.port}},
		HTTPS:  newService(runs.HTTPS),
		TFTP:   newService(runs.TFTP),
		DHCP:   dhcp{service: newService(runs.DHCP), Mode: h.settings.Now().DHCP},
	}
	if runs.HTTP.Status != listeners.Off {
		body.HTTP = newService(runs.HTTP)
	}
	body.Bootloaders.All, body.Bootloaders.Missing = h.overview.Bootloaders()
	if body.DHCP.Mode == settings.DHCPServer {
		if body.DHCP.InUse, body.DHCP.Addresses, err = h.networks.GivenOut(ctx); err != nil {
			response.Fail(c, err)
			return
		}
	}
	response.OK(c, body)
}
