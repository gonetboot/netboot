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
)

// PostBootloaders gets them, whether they are here or not. It goes on after the answer.
func (h *Handler) PostBootloaders(c *gin.Context) {
	last, err := h.media.AddBootloaders(c.Request.Context())
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.Accepted(c, h.bootloaders(last))
}
