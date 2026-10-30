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

// Package preview is what a machine would be sent, for a person to read before it is. It has no
// address of its own: whatever it is about, such as a boot entry, has one where it can be seen.
package preview

import (
	"errors"
	"unicode/utf16"

	"github.com/gin-gonic/gin"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/middlewares"
	"github.com/gonetboot/netboot/middlewares/response"
	"github.com/gonetboot/netboot/services/boot"
	"github.com/gonetboot/netboot/services/networkboot"
	"github.com/gonetboot/netboot/services/plan"
	"github.com/gonetboot/netboot/services/render"
)

// Preview shows it.
type Preview struct {
	writer  *boot.Writer
	network *networkboot.Service
}

// New makes one.
func New(writer *boot.Writer, network *networkboot.Service) *Preview {
	return &Preview{writer: writer, network: network}
}

// sent is what a machine would be sent.
type sent struct {
	Script file `json:"script"`
	// Answers is its answer file, and null for what installs nothing by itself.
	Answers *file `json:"answers"`
}

// file is one of the two, or why there would be none.
type file struct {
	Text  string `json:"text"`
	Error string `json:"error"`
}

// Show answers with it. There can be passwords in it, so it is for whoever may read those.
func (p *Preview) Show(c *gin.Context, what plan.For) {
	body, err := p.read(c, what)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, body)
}

// answers is an answer file by itself, with where the mistake is if it cannot be filled in.
type answers struct {
	file
	Line    int    `json:"line"`    // 0 when it is no one line
	Snippet string `json:"snippet"` // the one that it is in, if it is not in the file itself

	// Filled is what of the text was filled in, where that can be told.
	Filled []filled `json:"filled"`
}

// filled is a stretch of a text, by the letters as a browser counts them, and what it is of.
type filled struct {
	From    int      `json:"from"`
	To      int      `json:"to"`
	Line    int      `json:"line"`    // of the file, on which it says so
	Names   []string `json:"names"`   // of the values that it was made of
	Snippet string   `json:"snippet"` // or the one that it is
}

// ShowAnswerFile answers with only that, for whoever is writing it.
func (p *Preview) ShowAnswerFile(c *gin.Context, what plan.For) {
	all, err := p.sent(c, what)
	if err != nil {
		response.Fail(c, err)
		return
	}
	text, failed := all.AnswerFile(c.Request.Context())
	shown, err := written(text, failed)
	if err != nil {
		response.Fail(c, err)
		return
	}
	body := answers{file: shown, Filled: []filled{}}
	if failed == nil {
		body.Filled = toFilled(text, all.FilledIn(c.Request.Context(), text))
	}
	if mistake, any := errors.AsType[*render.Mistake](failed); any {
		body.Error, body.Line, body.Snippet = mistake.Why, mistake.Line, mistake.Snippet
	}
	response.OK(c, body)
}

// toFilled counts as a browser does, for which most letters are one and a few are two.
func toFilled(text string, all []render.Filled) []filled {
	body := make([]filled, len(all))
	at, units := 0, 0
	count := func(to int) int {
		for _, letter := range text[at:to] {
			units += utf16.RuneLen(letter)
		}
		at = to
		return units
	}
	for i, f := range all {
		body[i] = filled{From: count(f.From), To: count(f.To), Line: f.Line, Names: append([]string{}, f.Names...), Snippet: f.Snippet}
	}
	return body
}

func (p *Preview) sent(c *gin.Context, what plan.For) (*boot.Sent, error) {
	ctx := c.Request.Context()
	return p.writer.For(ctx, what, p.network.Base(ctx, middlewares.Address(c)))
}

func (p *Preview) read(c *gin.Context, what plan.For) (*sent, error) {
	ctx := c.Request.Context()
	all, err := p.sent(c, what)
	if err != nil {
		return nil, err
	}
	body := &sent{}
	if body.Script, err = written(all.Script(ctx)); err != nil || !all.Answers.Installs() {
		return body, err
	}
	answers, err := written(all.AnswerFile(ctx))
	body.Answers = &answers
	return body, err
}

// written takes the reason why a machine is not sent something for what there is to show. What
// is this server's own fault is none.
func written(text string, err error) (file, error) {
	if apierr.CodeOf(err) != "" {
		return file{Error: apierr.Message(err)}, nil
	}
	return file{Text: text}, err
}
