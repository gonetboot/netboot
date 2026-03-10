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

// Package boot answers machines: with what to boot, with what their installers ask for, and
// when those say how it went.
//
// None of them can sign in. A machine says which one it is by the address of its network card,
// and later by the token that is in the boot script it was sent.
package boot

import (
	"cmp"

	"github.com/gin-gonic/gin"

	"github.com/gonetboot/netboot/middlewares"
	"github.com/gonetboot/netboot/middlewares/response"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/boot"
	"github.com/gonetboot/netboot/services/installs"
	"github.com/gonetboot/netboot/services/plan"
	"github.com/gonetboot/netboot/services/settings"
	"github.com/gonetboot/netboot/services/strangers"
)

// Handler answers them.
type Handler struct {
	installs  *installs.Service
	strangers *strangers.Service
	writer    *boot.Writer
	settings  *settings.Service
}

// NewHandler makes one.
func NewHandler(i *installs.Service, s *strangers.Service, w *boot.Writer, set *settings.Service) *Handler {
	return &Handler{installs: i, strangers: s, writer: w, settings: set}
}

// machine is the one that an address was given to. When there is none, it says so and answers
// false.
func (h *Handler) machine(c *gin.Context) (*models.Machine, bool) {
	machine, err := h.installs.ByToken(c.Request.Context(), c.Param("token"))
	if err != nil {
		refuse(c, err)
		return nil, false
	}
	response.Note(c, "machine", machine.Name)
	return machine, true
}

// base is where a machine finds this server, without the slash that a path begins with.
func (h *Handler) base(c *gin.Context) string {
	return cmp.Or(h.settings.Now().PublicURL, middlewares.Address(c))
}

func (h *Handler) sent(c *gin.Context, machine *models.Machine) (*boot.Sent, error) {
	return h.writer.For(c.Request.Context(), plan.For{Machine: machine.ID}, h.base(c))
}

// address is where a machine asks from.
func address(c *gin.Context) models.IP {
	ip, _ := models.ParseIP(c.ClientIP()) // What cannot be read is none, which it may be.
	return ip
}

// say answers with text. What a machine is told can be something else a minute later, so
// nothing on the way may keep it.
func say(c *gin.Context, status int, text string) {
	c.Header("Cache-Control", "no-store")
	c.Data(status, "text/plain; charset=utf-8", []byte(text))
}

// refuse says what went wrong. An installer goes by the status, and to one that does not this
// is a comment. Only what a machine can know is in there: see response.Reason.
func refuse(c *gin.Context, err error) {
	why := response.Reason(c, err)
	say(c, why.Status(), "# netboot: "+why.Message+"\n")
}
