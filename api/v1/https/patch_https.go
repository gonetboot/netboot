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

package https

import (
	"github.com/gin-gonic/gin"

	"github.com/gonetboot/netboot/middlewares/response"
	"github.com/gonetboot/netboot/services/networkboot"
)

// PatchHTTPS changes the settings that are sent, and goes by them at once.
func (h *Handler) PatchHTTPS(c *gin.Context) {
	var changes map[string]string
	if !response.Bind(c, &changes) {
		return
	}
	by := networkboot.Visit{Host: c.Request.Host, Secure: c.Request.TLS != nil}
	if err := h.service.SaveHTTPS(c.Request.Context(), changes, by); err != nil {
		response.Fail(c, err)
		return
	}
	h.send(c)
}
