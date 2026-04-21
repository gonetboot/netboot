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

package ways

import (
	"github.com/gin-gonic/gin"

	"github.com/gonetboot/netboot/middlewares/response"
)

// PatchWay changes the settings that are sent, and has people sign in by them from then on.
func (h *Handler) PatchWay(c *gin.Context) {
	source, ok := h.of(c)
	if !ok {
		return
	}
	var changes map[string]string
	if !response.Bind(c, &changes) {
		return
	}
	if err := h.ways.Save(c.Request.Context(), source, h.ways.Reached(source, changes, h.address(c))); err != nil {
		response.Fail(c, err)
		return
	}
	h.send(c, source)
}
