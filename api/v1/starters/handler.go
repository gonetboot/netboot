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

// Package starters is the files that Netboot comes with: one for each installer, and the
// snippets they share.
package starters

import (
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/templates"
)

// Handler answers for them.
type Handler struct{ templates *templates.Service }

// NewHandler makes one.
func NewHandler(service *templates.Service) *Handler { return &Handler{templates: service} }

// starters is all of them, in the order they are offered in.
type starters struct {
	Templates []starter `json:"templates"`
	Snippets  []starter `json:"snippets"`
}

type starter struct {
	Name    string          `json:"name"`
	Comment string          `json:"comment"`
	Format  models.Format   `json:"format"`
	System  string          `json:"system"` // whose installer reads it, by the name of a picture
	State   templates.State `json:"state"`
	// ID is of what it is here, or of what keeps it out, and null when it is gone.
	ID *uint64 `json:"id"`
}

func toStarters(files []templates.StarterFile) []starter {
	all := make([]starter, len(files))
	for i, f := range files {
		all[i] = starter{Name: f.Name, Comment: f.Comment, Format: f.Format, System: f.System, State: f.State}
		if f.ID != 0 {
			all[i].ID = &f.ID
		}
	}
	return all
}
