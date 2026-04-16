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

type readRequest struct {
	Body string `json:"body"`
}

// reading is what a text says already, and what is wrong with it.
type reading struct {
	// Lines is where each directive is that it has, by the ID of the directive.
	Lines    map[string][]int `json:"lines"`
	Problems []problem        `json:"problems"`
}

type problem struct {
	Title string `json:"title"`
	More  string `json:"more"`
	Line  int    `json:"line"`  // 0 for the text as a whole
	Also  int    `json:"also"`  // another line that it is about, or 0
	Stops bool   `json:"stops"` // whether no install gets past it
	Mend  string `json:"mend"`  // the directive that puts it right
}

// PostRead says what a text has, and what an installer would trip over in it. No value that is
// kept here is in that, so it is for everybody who may read the file.
func (h *Handler) PostRead(c *gin.Context) {
	var req readRequest
	if !response.Bind(c, &req) {
		return
	}
	found, err := h.formats.Read(c.Request.Context(), models.Format(c.Param("format")), req.Body)
	if err != nil {
		response.Fail(c, err)
		return
	}
	body := reading{Lines: found.Lines, Problems: make([]problem, len(found.Problems))}
	for i, p := range found.Problems {
		body.Problems[i] = problem(p)
	}
	response.OK(c, body)
}
