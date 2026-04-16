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

type placeRequest struct {
	Body      string `json:"body"`
	Directive string `json:"directive"`
	// Values are for the fields of the directive. Without any it has its defaults, which is
	// enough to say where it would go.
	Values map[string]string `json:"values"`
}

// edit is a change to a text, in whole lines.
type edit struct {
	Line   int      `json:"line"`   // the first that goes, or that the new ones come before
	Remove int      `json:"remove"` // how many go
	Lines  []string `json:"lines"`  // what comes there
	Found  int      `json:"found"`  // the line that the directive is on afterwards
}

// PostPlace says how a text has to change to say what a directive does. It changes nothing.
func (h *Handler) PostPlace(c *gin.Context) {
	var req placeRequest
	if !response.Bind(c, &req) {
		return
	}
	to, err := h.formats.Place(models.Format(c.Param("format")), req.Body, req.Directive, req.Values)
	if err != nil {
		response.Fail(c, err)
		return
	}
	to.Lines = append([]string{}, to.Lines...)
	response.OK(c, edit(to))
}
