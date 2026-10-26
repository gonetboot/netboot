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

// Package templates is the answer files: everybody may look at them, and operators write them.
package templates

import (
	"time"

	"github.com/gonetboot/netboot/api/v1/preview"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/formats"
	"github.com/gonetboot/netboot/services/plan"
	"github.com/gonetboot/netboot/services/states"
	"github.com/gonetboot/netboot/services/templates"
)

// Handler answers for them.
type Handler struct {
	templates *templates.Service
	formats   *formats.Service
	machines  *states.Service
	plans     *plan.Service
	preview   *preview.Preview
}

// NewHandler makes one.
func NewHandler(service *templates.Service, f *formats.Service, machines *states.Service, plans *plan.Service, p *preview.Preview) *Handler {
	return &Handler{templates: service, formats: f, machines: machines, plans: plans, preview: p}
}

// about is what there is to say of a template besides what is in it.
type about struct {
	ID      uint64        `json:"id"`
	Name    string        `json:"name"`
	Comment string        `json:"comment"`
	Format  models.Format `json:"format"`

	// System is whose installer reads it, by the name of a picture. It is empty where neither
	// what uses it nor the starter file that it was says so.
	System string `json:"system"`
	// Starter is which starter file it was, and AsItCame whether nobody has changed that.
	Starter  string `json:"starter"`
	AsItCame bool   `json:"as_it_came"`

	// BootEntries is those that come with it. Groups and Machines are those that have it in place of
	// what they would get otherwise.
	BootEntries []entry `json:"boot_entries"`
	Groups      []named `json:"groups"`
	Machines    []named `json:"machines"`

	UpdatedAt time.Time `json:"updated_at"`
}

type named struct {
	ID   uint64 `json:"id"`
	Name string `json:"name"`
}

type entry struct {
	ID   uint64 `json:"id"`
	Name string `json:"name"`
	Icon string `json:"icon"`
}

func toAbout(t *templates.Template) about {
	a := about{
		ID: t.ID, Name: t.Name, Comment: t.Comment, Format: t.Format, System: t.System, Starter: t.Starter, AsItCame: t.AsItCame,
		BootEntries: make([]entry, len(t.Entries)), Groups: make([]named, len(t.Groups)), Machines: make([]named, len(t.Machines)),
		UpdatedAt: t.UpdatedAt,
	}
	for i, e := range t.Entries {
		a.BootEntries[i] = entry{ID: e.ID, Name: e.Name, Icon: e.Icon}
	}
	for i, g := range t.Groups {
		a.Groups[i] = named{ID: g.ID, Name: g.Name}
	}
	for i, m := range t.Machines {
		a.Machines[i] = named{ID: m.ID, Name: m.Name}
	}
	return a
}

// listed is what a list says of one.
type listed struct {
	about
	// Beginning is its first lines, each only as far as there is room for on a page.
	Beginning string `json:"beginning"`
}

// template is all of one.
type template struct {
	about
	Body string `json:"body"`
	// Version is to be sent back with a change, so that it is not written over what somebody else
	// has saved meanwhile.
	Version string `json:"version"`
	// WrittenFor is the machines that get it, whoever has chosen it for them.
	WrittenFor []named `json:"written_for"`
}

func toTemplate(t *templates.Template, fleet *states.Fleet) template {
	body := template{about: toAbout(t), Body: t.Body, Version: templates.Version(t.Template), WrittenFor: []named{}}
	for _, m := range fleet.Machines {
		if m.Template != nil && m.Template.ID == t.ID {
			body.WrittenFor = append(body.WrittenFor, named{ID: m.ID, Name: m.Name})
		}
	}
	return body
}

// templateRequest is what a template is to be. What is left out stays as it is, and of a new
// one is empty.
type templateRequest struct {
	Name    *string        `json:"name"`
	Comment *string        `json:"comment"`
	Format  *models.Format `json:"format"`
	Body    *string        `json:"body"`

	// Version is of what was changed. When something else has been saved since, this is refused.
	// Without one, it is written over whatever there is.
	Version string `json:"version"`
}

func (r *templateRequest) change() templates.Change {
	return templates.Change{Name: r.Name, Comment: r.Comment, Format: r.Format, Body: r.Body, Version: r.Version}
}
