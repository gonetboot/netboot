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

// Package general is the settings of the server itself, and what it is running on.
package general

import (
	"time"

	"github.com/gin-gonic/gin"

	"github.com/gonetboot/netboot/middlewares"
	"github.com/gonetboot/netboot/middlewares/response"
	"github.com/gonetboot/netboot/services/settings"
)

// Server is what it was started with, which cannot be changed while it runs.
type Server struct {
	Version   string    `json:"version"`
	StartedAt time.Time `json:"started_at"`
	Address   string    `json:"address"`
	Engine    string    `json:"engine"`
	Database  string    `json:"database"`
}

// Handler answers for them.
type Handler struct {
	settings *settings.Service
	server   Server
}

// NewHandler makes one.
func NewHandler(service *settings.Service, server Server) *Handler {
	return &Handler{settings: service, server: server}
}

type general struct {
	Settings map[string]string `json:"settings"`
	Fixed    map[string]string `json:"fixed"` // by which variable of the environment, for those that are
	Proxy    *proxy            `json:"proxy"`
	Metrics  metrics           `json:"metrics"`
	Server   Server            `json:"server"`
}

// proxy is one that this request came through and that nobody has said to trust.
type proxy struct {
	Address string `json:"address"`
	For     string `json:"for"`
}

type metrics struct {
	Token  bool       `json:"token"` // it takes one to read them
	Fixed  string     `json:"fixed"`
	MadeAt *time.Time `json:"made_at"`
}

// send answers with all of it.
func (h *Handler) send(c *gin.Context) {
	who := h.settings.Metrics()
	body := general{Server: h.server, Metrics: metrics{Token: who.Token, Fixed: who.Fixed, MadeAt: who.Made}}
	body.Settings, body.Fixed = h.settings.Texts(settings.General)
	if address, client, ok := middlewares.Unheeded(c); ok {
		body.Proxy = &proxy{Address: address.String(), For: client.String()}
	}
	response.OK(c, body)
}
