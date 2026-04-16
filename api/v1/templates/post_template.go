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

package templates

import (
	"github.com/gin-gonic/gin"

	"github.com/gonetboot/netboot/middlewares/response"
	"github.com/gonetboot/netboot/services/states"
)

type newTemplateRequest struct {
	templateRequest
	// Choices is what the file is to be made from, when nothing is said of what is in it. See the
	// choices of its format.
	Choices map[string]string `json:"choices"`
}

// PostTemplate adds one. Without anything in it, it begins as files of its format do.
func (h *Handler) PostTemplate(c *gin.Context) {
	var req newTemplateRequest
	if !response.Bind(c, &req) {
		return
	}
	if req.Body == nil && req.Format != nil {
		body, err := h.formats.Start(*req.Format, req.Choices)
		if err != nil {
			response.Fail(c, err)
			return
		}
		req.Body = &body
	}
	row, err := h.templates.Add(c.Request.Context(), req.change())
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.Created(c, toTemplate(row, &states.Fleet{}))
}
