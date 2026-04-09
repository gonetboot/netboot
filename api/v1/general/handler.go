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
	"github.com/gonetboot/netboot/services/media"
	"github.com/gonetboot/netboot/services/settings"
)

// Server is what it was started with, which cannot be changed while it runs.
type Server struct {
	Version   string    `json:"version"`
	StartedAt time.Time `json:"started_at"`
	Address   string    `json:"address"`
	Engine    string    `json:"engine"`
	Database  string    `json:"database"`
	Files     string    `json:"files"`  // the folder with what machines fetch
	Images    string    `json:"images"` // the one that images are put into by hand
}

// Handler answers for them.
type Handler struct {
	settings *settings.Service
	media    *media.Service
	server   Server
}

// NewHandler makes one.
func NewHandler(service *settings.Service, systems *media.Service, server Server) *Handler {
	return &Handler{settings: service, media: systems, server: server}
}

type general struct {
	Settings map[string]string `json:"settings"`
	Fixed    map[string]string `json:"fixed"` // by which variable of the environment, for those that are
	Proxy    *proxy            `json:"proxy"`
	Metrics  metrics           `json:"metrics"`
	Server   Server            `json:"server"`
	Disk     *disk             `json:"disk"` // where the files are, if it can be asked
}

// disk is how full one is, in bytes.
type disk struct {
	All   int64 `json:"all"`
	Free  int64 `json:"free"`
	Media int64 `json:"media"` // what the systems take that machines boot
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
	// Nobody has to go without the settings because of a disk.
	if room, err := h.media.Store.Disk(); err == nil {
		taken, err := h.media.Taken(c.Request.Context())
		if err != nil {
			response.Fail(c, err)
			return
		}
		body.Disk = &disk{All: room.All, Free: room.Free, Media: taken}
	}
	response.OK(c, body)
}
