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

// Package snippets is the pieces that answer files share: everybody may look at them, and
// operators write them.
package snippets

import (
	"time"

	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/templates"
)

// Handler answers for them.
type Handler struct{ templates *templates.Service }

// NewHandler makes one.
func NewHandler(service *templates.Service) *Handler { return &Handler{templates: service} }

// listed is what a list says of a snippet.
type listed struct {
	ID      uint64        `json:"id"`
	Name    string        `json:"name"`
	Comment string        `json:"comment"`
	Format  models.Format `json:"format"`

	// Starter is which starter file it was, and AsItCame whether nobody has changed that.
	Starter  string `json:"starter"`
	AsItCame bool   `json:"as_it_came"`

	// ForWindows is whether it is what Windows PE runs, which no file includes.
	ForWindows bool `json:"for_windows"`
	// IncludedBy is what cannot be filled in without it.
	IncludedBy []includer `json:"included_by"`

	UpdatedAt time.Time `json:"updated_at"`
}

// includer is a template, another snippet, a boot entry, a group or a machine.
type includer struct {
	Kind   string        `json:"kind"`
	ID     uint64        `json:"id"`
	Name   string        `json:"name"`
	Format models.Format `json:"format"`
	System string        `json:"system"`
}

func toListed(s *templates.Snippet) listed {
	by := make([]includer, len(s.IncludedBy))
	for i, one := range s.IncludedBy {
		by[i] = includer{Kind: one.Kind, ID: one.ID, Name: one.Name, Format: one.Format, System: one.System}
	}
	return listed{
		ID: s.ID, Name: s.Name, Comment: s.Comment, Format: s.Format, Starter: s.Starter, AsItCame: s.AsItCame,
		ForWindows: s.ForWindows, IncludedBy: by, UpdatedAt: s.UpdatedAt,
	}
}

// snippet is all of one.
type snippet struct {
	listed
	Body string `json:"body"`
	// Version is to be sent back with a change, so that it is not written over what somebody else
	// has saved meanwhile.
	Version string `json:"version"`
}

func toSnippet(s *templates.Snippet) snippet {
	return snippet{listed: toListed(s), Body: s.Body, Version: templates.Version(models.Template(s.Snippet))}
}

// snippetRequest is what a snippet is to be. What is left out stays as it is, and of a new one
// is empty.
type snippetRequest struct {
	Name    *string        `json:"name"`
	Comment *string        `json:"comment"`
	Format  *models.Format `json:"format"`
	Body    *string        `json:"body"`

	// Version is of what was changed. When something else has been saved since, this is refused.
	// Without one, it is written over whatever there is.
	Version string `json:"version"`
}

func (r *snippetRequest) change() templates.Change {
	return templates.Change{Name: r.Name, Comment: r.Comment, Format: r.Format, Body: r.Body, Version: r.Version}
}
