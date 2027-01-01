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

// Package https is the addresses about how the pages come over HTTPS.
package https

import (
	"time"

	"github.com/gin-gonic/gin"

	"github.com/gonetboot/netboot/middlewares/response"
	"github.com/gonetboot/netboot/services/listeners"
	"github.com/gonetboot/netboot/services/networkboot"
	"github.com/gonetboot/netboot/services/settings"
)

// Handler answers for them.
type Handler struct {
	settings *settings.Service
	service  *networkboot.Service
}

// NewHandler makes one.
func NewHandler(set *settings.Service, boot *networkboot.Service) *Handler {
	return &Handler{settings: set, service: boot}
}

type https struct {
	Settings    map[string]string `json:"settings"`
	Certificate *certificate      `json:"certificate"` // which there is none of until it was on once

	Status listeners.Status `json:"status"`
	Port   int              `json:"port"` // that it listens on, and 0 while it does not
	Why    string           `json:"why"`  // it does not, where it is meant to
}

// certificate is what the one says that browsers are shown. Its key nobody is.
type certificate struct {
	Names  []string  `json:"names"`  // and addresses, that it is for
	Issuer string    `json:"issuer"` // nobody, for one that this server has made
	From   time.Time `json:"from"`
	Until  time.Time `json:"until"`
	SHA256 string    `json:"sha256"`
}

// send answers with all of it.
func (h *Handler) send(c *gin.Context) {
	runs := h.service.Running().HTTPS
	body := https{Settings: h.settings.Texts(settings.HTTPS), Status: runs.Status, Why: runs.Why}
	if len(runs.Addrs) > 0 {
		body.Port = int(runs.Addrs[0].Port())
	}
	is, err := h.service.Certificate()
	if err != nil {
		response.Fail(c, err)
		return
	}
	if is != nil {
		one := certificate(*is)
		body.Certificate = &one
	}
	response.OK(c, body)
}
