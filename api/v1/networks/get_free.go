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

package networks

import (
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/gonetboot/netboot/middlewares/response"
)

// mostFree is how many addresses are told at once, which is a network of the usual size.
const mostFree = 256

// GetFree is the next address that nobody has, or as many of them as count says.
func (h *Handler) GetFree(c *gin.Context) {
	id, ok := response.ID(c, "id")
	if !ok {
		return
	}
	count := 1
	if n, err := strconv.Atoi(c.Query("count")); err == nil && n > 0 {
		count = min(n, mostFree)
	}
	free, err := h.networks.Free(c.Request.Context(), id, count)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.Items(c, free)
}
