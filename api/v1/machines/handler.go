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

// Package machines is the machines that boot from here: everybody may look, and operators add
// and change them and have them install.
package machines

import (
	"github.com/gin-gonic/gin"

	"github.com/gonetboot/netboot/api/v1/asked"
	"github.com/gonetboot/netboot/api/v1/preview"
	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/middlewares/response"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/installs"
	"github.com/gonetboot/netboot/services/machines"
)

// Handler answers for them.
type Handler struct {
	machines *machines.Service
	installs *installs.Service
	preview  *preview.Preview
}

// NewHandler makes one.
func NewHandler(service *machines.Service, asks *installs.Service, p *preview.Preview) *Handler {
	return &Handler{machines: service, installs: asks, preview: p}
}

// machineRequest is what a machine is to be. What is left out stays as it is, and of a new one
// is empty.
type machineRequest struct {
	Name        *string                   `json:"name"`
	Comment     *string                   `json:"comment"`
	Stage       *models.Stage             `json:"stage"`
	Hostname    *string                   `json:"hostname"`
	GroupID     response.Nullable[uint64] `json:"group_id"`
	BootEntryID response.Nullable[uint64] `json:"boot_entry_id"`
	TemplateID  response.Nullable[uint64] `json:"template_id"`
	Cmdline     *string                   `json:"cmdline"`
	Variables   *map[string]string        `json:"variables"`
	// Interfaces takes the place of all that it has.
	Interfaces *[]cardRequest `json:"interfaces"`
}

// cardRequest is an interface as it is to be.
type cardRequest struct {
	Name    string `json:"name"`
	MAC     string `json:"mac"`
	Address string `json:"address"`
	Fixed   bool   `json:"fixed"`
	// In place of an address it can be given the next one on a network that nobody has. That is
	// looked for beside those of its group, or after another one.
	NextFreeOn    uint64 `json:"next_free_on"`
	NextFreeAfter string `json:"next_free_after"`
	Gateway       string `json:"gateway"`
	MTU           int    `json:"mtu"`
	DNSName       string `json:"dns_name"`
	VLAN          int    `json:"vlan"`
	IPv6Address   string `json:"ipv6_address"`
	IPv6Prefix    int    `json:"ipv6_prefix"`
	IPv6Gateway   string `json:"ipv6_gateway"`
	Primary       bool   `json:"primary"`
}

func (r *machineRequest) change() machines.Change {
	change := machines.Change{
		Name: r.Name, Comment: r.Comment, Stage: r.Stage, Hostname: r.Hostname, GroupID: r.GroupID.To, BootEntryID: r.BootEntryID.To,
		TemplateID: r.TemplateID.To, Cmdline: r.Cmdline, Variables: r.Variables,
	}
	if r.Interfaces != nil {
		cards := make([]machines.Card, len(*r.Interfaces))
		for i, card := range *r.Interfaces {
			cards[i] = machines.Card(card)
		}
		change.Cards = &cards
	}
	return change
}

// idsRequest is machines that something is to be done to.
type idsRequest struct {
	IDs []uint64 `json:"ids"`
}

// askRequest is machines that are to install or start what they boot.
type askRequest struct {
	idsRequest

	// BootEntries is what each of them boots as far as whoever asks can tell, by its number. One
	// that somebody has set to something else since then is left alone.
	BootEntries map[uint64]uint64 `json:"boot_entries"`
}

func (h *Handler) ask(c *gin.Context, install bool) {
	var req askRequest
	if !picked(c, &req, &req.IDs) {
		return
	}
	count, not, err := h.installs.AskAsSeen(c.Request.Context(), install, req.BootEntries, req.IDs...)
	if err != nil {
		response.Fail(c, err)
		return
	}
	asked.Show(c, count, not)
}

// mostPicked is how many machines something can be done to at once. A database takes only so
// many numbers in one question.
const mostPicked = 10_000

// picked reads a request about several machines, whose numbers are to be found at ids. When
// there are none, it says so and answers false.
func picked(c *gin.Context, into any, ids *[]uint64) bool {
	if !response.Bind(c, into) {
		return false
	}
	wrong := apierr.Fields{}
	if len(*ids) == 0 {
		wrong.Add("ids", "Pick a machine first.")
	}
	if len(*ids) > mostPicked {
		wrong.Add("ids", "This can be done to %d machines at a time.", mostPicked)
	}
	if err := wrong.Err(); err != nil {
		response.Fail(c, err)
		return false
	}
	return true
}
