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

package starters

import (
	"github.com/gin-gonic/gin"

	"github.com/gonetboot/netboot/middlewares/response"
)

type text struct {
	Body string `json:"body"`
}

// GetStarter is what one of them says in this version. Saving that over one that somebody has
// changed has it kept up to date again.
func (h *Handler) GetStarter(c *gin.Context) {
	body, err := h.templates.StarterText(c.Param("name"))
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, text{Body: body})
}
