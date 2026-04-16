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
	"github.com/gonetboot/netboot/services/plan"
)

// previewRequest is what a template is to be read as.
type previewRequest struct {
	// MachineID is whose values it is filled in with. Without one, those of a machine that is
	// made up.
	MachineID uint64 `json:"machine_id"`
	// Changes is what is to be different about the template, as if it had been saved.
	Changes templateRequest `json:"changes"`
}

// PostPreview fills one in for a machine. It changes nothing.
func (h *Handler) PostPreview(c *gin.Context) {
	id, ok := response.ID(c, "id")
	if !ok {
		return
	}
	var req previewRequest
	if !response.Bind(c, &req) {
		return
	}
	draft, err := h.templates.Draft(c.Request.Context(), id, req.Changes.change())
	if err != nil {
		response.Fail(c, err)
		return
	}
	h.preview.ShowAnswerFile(c, plan.For{Machine: req.MachineID, Answers: &draft.Template})
}
