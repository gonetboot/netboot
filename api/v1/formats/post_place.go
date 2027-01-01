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
	"github.com/gonetboot/netboot/services/directives"
	"github.com/gonetboot/netboot/services/formats"
)

type placeRequest struct {
	Body      string `json:"body"`
	Directive string `json:"directive"`

	// Line is that of a setting which is there, to answer it in another way. Without one, the
	// directive is put in.
	Line int `json:"line"`

	// Values are for the fields of the directive. What is not among them stays as it is, and is the
	// default in one that is put in.
	Values map[string]string `json:"values"`
}

// edit is a change to a text, in whole lines.
type edit struct {
	Line   int      `json:"line"`   // the first that goes, or that the new ones come before
	Remove int      `json:"remove"` // how many go
	Lines  []string `json:"lines"`  // what comes there
	Found  int      `json:"found"`  // the line that the directive is on afterwards, or was on
}

// edited is a change, with what the text says once it is made.
type edited struct {
	edit
	Reading reading `json:"reading"`
}

// PostPlace says how a text has to change to say what a directive does. It changes nothing.
func (h *Handler) PostPlace(c *gin.Context) {
	var req placeRequest
	if !response.Bind(c, &req) {
		return
	}
	done, err := h.formats.Place(c.Request.Context(), models.Format(c.Param("format")), req.Body, req.Directive, req.Line, req.Values)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, toEdited(done))
}

func toEdit(e directives.Edit) edit {
	e.Lines = append([]string{}, e.Lines...)
	return edit(e)
}

func toEdited(done formats.Edited) edited {
	return edited{edit: toEdit(done.Edit), Reading: toReading(done.Reading)}
}
