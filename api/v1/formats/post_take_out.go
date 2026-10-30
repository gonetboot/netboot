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

package formats

import (
	"github.com/gin-gonic/gin"

	"github.com/gonetboot/netboot/middlewares/response"
	"github.com/gonetboot/netboot/models"
)

type takeOutRequest struct {
	Body      string `json:"body"`
	Directive string `json:"directive"`
	Line      int    `json:"line"` // the first of those that it is on
}

// PostTakeOut says how a text has to change to say nothing of a setting any more. It changes
// nothing.
func (h *Handler) PostTakeOut(c *gin.Context) {
	var req takeOutRequest
	if !response.Bind(c, &req) {
		return
	}
	done, err := h.formats.TakeOut(c.Request.Context(), models.Format(c.Param("format")), req.Body, req.Directive, req.Line)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, toEdited(done))
}
