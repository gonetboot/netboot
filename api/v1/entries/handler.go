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

// Package entries is what machines can be told to boot: everybody may look, and operators say
// what there is.
package entries

import (
	"time"

	"github.com/gonetboot/netboot/api/v1/preview"
	"github.com/gonetboot/netboot/middlewares/response"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/answers"
	"github.com/gonetboot/netboot/services/boot"
	"github.com/gonetboot/netboot/services/entries"
	"github.com/gonetboot/netboot/services/states"
	"github.com/gonetboot/netboot/services/variables"
)

// Handler answers for them.
type Handler struct {
	entries  *entries.Service
	preview  *preview.Preview
	editions boot.Editions
}

// NewHandler makes one.
func NewHandler(service *entries.Service, p *preview.Preview, editions boot.Editions) *Handler {
	return &Handler{entries: service, preview: p, editions: editions}
}

// named is something else that an entry goes with.
type named struct {
	ID   uint64 `json:"id"`
	Name string `json:"name"`
}

// template is the answer file that an entry comes with.
type template struct {
	ID     uint64        `json:"id"`
	Name   string        `json:"name"`
	Format models.Format `json:"format"`
}

// listed is what a list says of an entry.
type listed struct {
	ID          uint64        `json:"id"`
	Name        string        `json:"name"`
	Slug        string        `json:"slug"`
	Description string        `json:"description"`
	Icon        string        `json:"icon"`
	Arch        models.Arch   `json:"arch"`
	Method      models.Method `json:"method"`

	// Lacks is what a machine would need to boot it and is not there yet.
	Lacks []string `json:"lacks"`
	// Installs is whether it does so by itself, which takes an answer file. That is Template, for
	// each machine that has no other one by its own choice or its group's.
	Installs bool      `json:"installs"`
	Template *template `json:"template"`
	// Reads is the format of the answer file that its installer reads, and empty where nobody can
	// say. There is none for what makes nothing of an answer file.
	Reads *models.Format `json:"reads"`
	// UsualMinutes is about how long that takes here, and nothing before one has ended.
	UsualMinutes *int `json:"usual_minutes"`

	// Machines is those that boot it, by their own choice or their group's.
	Machines []states.Machine `json:"machines"`
}

func toListed(e *entries.Entry) listed {
	l := listed{
		ID: e.ID, Name: e.Name, Slug: e.Slug, Description: e.Description, Icon: e.Icon, Arch: e.Arch, Method: e.Method,
		Lacks: append([]string{}, e.Lacks()...), Installs: e.TemplateID != nil, UsualMinutes: states.Minutes(e.Usual),
		Machines: append([]states.Machine{}, e.Machines...),
	}
	if e.Template != nil {
		l.Template = &template{ID: e.Template.ID, Name: e.Template.Name, Format: e.Template.Format}
	}
	if format, takes := answers.Reads(&e.BootEntry); takes {
		l.Reads = &format
	}
	return l
}

// entry is all there is to say of one.
type entry struct {
	listed

	Kernel      string            `json:"kernel"`
	Initrds     []string          `json:"initrds"`
	Shim        string            `json:"shim"`
	Cmdline     string            `json:"cmdline"`
	Files       map[string]string `json:"files"`
	WimbootArgs string            `json:"wimboot_args"`
	Image       string            `json:"image"`
	Script      string            `json:"script"`

	// Variables is those that whoever asks may read, and HiddenVariables the names of the rest.
	Variables       map[string]string `json:"variables"`
	HiddenVariables []string          `json:"hidden_variables"`

	// Groups is those that are set to it.
	Groups []named `json:"groups"`

	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func toEntry(e *entries.Entry, secrets bool) entry {
	shown, hidden := variables.Shown(e.Variables, secrets)
	groups := make([]named, len(e.Groups))
	for i, group := range e.Groups {
		groups[i] = named{ID: group.ID, Name: group.Name}
	}
	return entry{
		listed: toListed(e),
		Kernel: e.Kernel, Initrds: e.Initrds, Shim: e.Shim, Cmdline: e.Cmdline, Files: e.Files, WimbootArgs: e.WimbootArgs,
		Image: e.Image, Script: e.Script, Variables: shown, HiddenVariables: hidden,
		Groups: groups, CreatedAt: e.CreatedAt, UpdatedAt: e.UpdatedAt,
	}
}

// entryRequest is what an entry is to be. What is left out stays as it is, and of a new one is
// empty.
type entryRequest struct {
	Name        *string        `json:"name"`
	Slug        *string        `json:"slug"`
	Description *string        `json:"description"`
	Icon        *string        `json:"icon"`
	Arch        *models.Arch   `json:"arch"`
	Method      *models.Method `json:"method"`

	Kernel      *string            `json:"kernel"`
	Initrds     *[]string          `json:"initrds"`
	Shim        *string            `json:"shim"`
	Cmdline     *string            `json:"cmdline"`
	Files       *map[string]string `json:"files"`
	WimbootArgs *string            `json:"wimboot_args"`
	Image       *string            `json:"image"`
	Script      *string            `json:"script"`

	TemplateID response.Nullable[uint64] `json:"template_id"`
	Variables  *map[string]string        `json:"variables"`
}

func (r *entryRequest) change() entries.Change {
	return entries.Change{
		Name: r.Name, Slug: r.Slug, Description: r.Description, Icon: r.Icon, Arch: r.Arch, Method: r.Method,
		Kernel: r.Kernel, Initrds: r.Initrds, Shim: r.Shim, Cmdline: r.Cmdline, Files: r.Files, WimbootArgs: r.WimbootArgs,
		Image: r.Image, Script: r.Script, TemplateID: r.TemplateID.To, Variables: r.Variables,
	}
}
