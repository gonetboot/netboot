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
)

type readRequest struct {
	Body string `json:"body"`
}

// reading is what a text says already, and what is wrong with it.
type reading struct {
	Settings []setting `json:"settings"`
	Parts    []part    `json:"parts"`
	Notes    []lines   `json:"notes"`   // which are only there for people
	ByHand   []lines   `json:"by_hand"` // which no directive knows
	Problems []problem `json:"problems"`

	// Unreadable is whether nothing can be made of it. All else is a guess then.
	Unreadable bool `json:"unreadable"`

	// Where is the line that each directive is on, by its ID.
	Where map[string][]int `json:"lines"`
}

// setting is a directive as a text has it. It is known by the first of its lines.
type setting struct {
	ID     string            `json:"id"`
	Lines  []lines           `json:"lines"`
	Values map[string]string `json:"values"` // or null, if it says what nobody could answer
	Within *within           `json:"within"`
}

type within struct {
	Word string `json:"word"`
	Says string `json:"says"`
	Line int    `json:"line"`
}

type lines struct {
	From int `json:"from"`
	To   int `json:"to"`
}

type part struct {
	lines
	Title   string   `json:"title"`
	Heading int      `json:"heading"` // how many lines its heading is on
	Section string   `json:"section"`
	Offers  []string `json:"offers"` // the sections that there is more of for it
}

type problem struct {
	Title string `json:"title"`
	More  string `json:"more"`
	Line  int    `json:"line"`  // 0 for the text as a whole
	Also  int    `json:"also"`  // another line that it is about, or 0
	Stops bool   `json:"stops"` // whether no install gets past it
	Mend  string `json:"mend"`  // the directive that puts it right
	Fix   *edit  `json:"fix"`   // or the change that does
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
	response.OK(c, toReading(found))
}

func toReading(found directives.Reading) reading {
	body := reading{
		Settings: make([]setting, len(found.Settings)), Parts: make([]part, len(found.Parts)),
		Notes: toLines(found.Notes), ByHand: toLines(found.ByHand),
		Problems: make([]problem, len(found.Problems)), Unreadable: found.Unreadable, Where: map[string][]int{},
	}
	for i, s := range found.Settings {
		body.Settings[i] = setting{ID: s.ID, Lines: toLines(s.Lines), Values: s.Values}
		if s.Within != nil {
			in := within(*s.Within)
			body.Settings[i].Within = &in
		}
		body.Where[s.ID] = append(body.Where[s.ID], s.Lines[0].From)
	}
	for i, p := range found.Parts {
		body.Parts[i] = part{lines: lines(p.Lines), Title: p.Title, Heading: p.Heading, Section: p.Section, Offers: append([]string{}, p.Offers...)}
	}
	for i, p := range found.Problems {
		body.Problems[i] = problem{Title: p.Title, More: p.More, Line: p.Line, Also: p.Also, Stops: p.Stops, Mend: p.Mend}
		if p.Fix != nil {
			fix := toEdit(*p.Fix)
			body.Problems[i].Fix = &fix
		}
	}
	return body
}

func toLines(some []directives.Lines) []lines {
	all := make([]lines, len(some))
	for i, one := range some {
		all[i] = lines(one)
	}
	return all
}
