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

package media

import (
	"github.com/gin-gonic/gin"

	"github.com/gonetboot/netboot/middlewares/response"
	"github.com/gonetboot/netboot/services/media"
)

// bootloaders is what machines load before anything else.
type bootloaders struct {
	Files []bootloader `json:"files"`
	Hosts []string     `json:"hosts"` // who publishes them
	// Last is how it went the last time that somebody got them, if anybody has.
	Last *system `json:"last"`
}

type bootloader struct {
	File    string `json:"file"`
	For     string `json:"for"`
	Windows bool   `json:"windows"` // it is loaded only before Windows
	Here    bool   `json:"here"`
}

// GetBootloaders says which of them are here.
func (h *Handler) GetBootloaders(c *gin.Context) {
	last, err := h.media.Loaders(c.Request.Context())
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, h.bootloaders(last))
}

func (h *Handler) bootloaders(last *media.System) bootloaders {
	all := bootloaders{Hosts: append([]string{}, h.media.LoaderHosts()...)}
	for _, b := range h.media.Store.Bootloaders() {
		all.Files = append(all.Files, bootloader{File: b.File, For: b.For, Windows: b.Windows, Here: b.Here})
	}
	if last != nil {
		all.Last = new(toSystem(last))
	}
	return all
}
