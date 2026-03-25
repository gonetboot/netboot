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

// Package networkboot is the settings of how a machine finds this server when it asks to boot,
// and whether what they say comes to pass.
package networkboot

import (
	"time"

	"github.com/gin-gonic/gin"

	"github.com/gonetboot/netboot/middlewares/response"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/listeners"
	service "github.com/gonetboot/netboot/services/networkboot"
	"github.com/gonetboot/netboot/services/settings"
)

// Handler answers for them.
type Handler struct {
	settings *settings.Service
	service  *service.Service
}

// NewHandler makes one.
func NewHandler(set *settings.Service, boot *service.Service) *Handler {
	return &Handler{settings: set, service: boot}
}

type networkBoot struct {
	Settings map[string]string `json:"settings"`
	Fixed    map[string]string `json:"fixed"` // by which variable of the environment, for those that are

	Address  string `json:"address"`   // that machines are told where the settings say none
	GivesOut bool   `json:"gives_out"` // a network has addresses for machines without one

	TFTP listener `json:"tftp"`
	DHCP listener `json:"dhcp"`
}

type listener struct {
	Status    listeners.Status `json:"status"`
	Since     *time.Time       `json:"since"`
	Addresses []string         `json:"addresses"` // that it listens at
	Why       string           `json:"why"`       // it does not, where it is meant to
}

func newListener(state listeners.State) listener {
	one := listener{Status: state.Status, Addresses: []string{}, Why: state.Why}
	if !state.Since.IsZero() {
		one.Since = &state.Since
	}
	for _, addr := range state.Addrs {
		one.Addresses = append(one.Addresses, addr.String())
	}
	return one
}

// send answers with all of it.
func (h *Handler) send(c *gin.Context) {
	state, err := h.service.State(c.Request.Context())
	if err != nil {
		response.Fail(c, err)
		return
	}
	body := networkBoot{
		Address: models.IP{Addr: state.Address}.String(), GivesOut: state.GivesOut,
		TFTP: newListener(state.TFTP), DHCP: newListener(state.DHCP),
	}
	body.Settings, body.Fixed = h.settings.Texts(settings.NetworkBoot)
	response.OK(c, body)
}
