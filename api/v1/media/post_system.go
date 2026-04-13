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
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/media"
)

type systemRequest struct {
	System  string      `json:"system"`
	Version string      `json:"version"`
	Arch    models.Arch `json:"arch"`

	// These are for what the catalogue does not have.
	Name string `json:"name"`
	Icon string `json:"icon"`

	from
}

// PostSystem gets one that is not here. It goes on after the answer. An image that is to be
// uploaded is sent next: see PutImage.
func (h *Handler) PostSystem(c *gin.Context) {
	var req systemRequest
	if !response.Bind(c, &req) {
		return
	}
	row, err := h.media.Add(c.Request.Context(), media.Want{
		System: req.System, Version: req.Version, Arch: req.Arch, Name: req.Name, Icon: req.Icon, From: req.from.from(),
	})
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.Accepted(c, toSystem(row))
}
