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

package defaults

import (
	"github.com/gin-gonic/gin"

	"github.com/gonetboot/netboot/middlewares/response"
)

type changes struct {
	// Variables is those that are to be something else, and null for one that is to go. The
	// others stay as they are.
	Variables map[string]*string `json:"variables"`
}

// PatchDefaults changes some of it, and answers with all of it.
func (h *Handler) PatchDefaults(c *gin.Context) {
	var req changes
	if !response.Bind(c, &req) {
		return
	}
	all, err := h.defaults.Change(c.Request.Context(), req.Variables)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, told{all})
}
