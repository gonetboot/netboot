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

// PostAgain gets one once more, from where it came or from somewhere else. When that is not
// said, it is where it came from.
func (h *Handler) PostAgain(c *gin.Context) {
	id, ok := response.ID(c, "id")
	if !ok {
		return
	}
	var req from
	if !response.Bind(c, &req) {
		return
	}
	var another *media.From
	if req != (from{}) {
		another = new(req.from())
	}
	row, err := h.media.Again(c.Request.Context(), id, another)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.Accepted(c, toSystem(row))
}
