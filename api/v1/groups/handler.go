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

// Package groups is machines that boot the same, set in one place: everybody may look, and
// operators change them and have their machines install.
package groups

import (
	"time"

	"github.com/gonetboot/netboot/middlewares/response"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/groups"
	"github.com/gonetboot/netboot/services/states"
	"github.com/gonetboot/netboot/services/variables"
)

// Handler answers for them.
type Handler struct{ groups *groups.Service }

// NewHandler makes one.
func NewHandler(service *groups.Service) *Handler { return &Handler{groups: service} }

// bootEntry is what a group is set to.
type bootEntry struct {
	ID   uint64 `json:"id"`
	Name string `json:"name"`
	Icon string `json:"icon"`
}

// template is the answer file that a group has for its machines.
type template struct {
	ID     uint64        `json:"id"`
	Name   string        `json:"name"`
	Format models.Format `json:"format"`
}

// listed is what a list says of a group.
type listed struct {
	ID          uint64 `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`

	// BootEntry is what its machines boot that name nothing themselves, and Template their answer
	// file in place of the one that the entry has. Paused sends all of them to their own disks.
	BootEntry *bootEntry `json:"boot_entry"`
	Template  *template  `json:"template"`
	Paused    bool       `json:"paused"`

	Machines []states.Machine `json:"machines"`
}

func toListed(g *groups.Group) listed {
	l := listed{
		ID: g.ID, Name: g.Name, Description: g.Description, Paused: g.Paused, Machines: append([]states.Machine{}, g.Machines...),
	}
	if g.BootEntry != nil {
		l.BootEntry = &bootEntry{ID: g.BootEntry.ID, Name: g.BootEntry.Name, Icon: g.BootEntry.Icon}
	}
	if g.Template != nil {
		l.Template = &template{ID: g.Template.ID, Name: g.Template.Name, Format: g.Template.Format}
	}
	return l
}

// group is all there is to say of one.
type group struct {
	listed

	Cmdline string `json:"cmdline"`
	// Variables is those that whoever asks may read, and HiddenVariables the names of the rest.
	Variables       map[string]string `json:"variables"`
	HiddenVariables []string          `json:"hidden_variables"`

	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func toGroup(g *groups.Group, secrets bool) group {
	shown, hidden := variables.Shown(g.Variables, secrets)
	return group{
		listed: toListed(g), Cmdline: g.Cmdline, Variables: shown, HiddenVariables: hidden, CreatedAt: g.CreatedAt, UpdatedAt: g.UpdatedAt,
	}
}

// groupRequest is what a group is to be. What is left out stays as it is, and of a new one is
// empty.
type groupRequest struct {
	Name        *string                   `json:"name"`
	Description *string                   `json:"description"`
	BootEntryID response.Nullable[uint64] `json:"boot_entry_id"`
	TemplateID  response.Nullable[uint64] `json:"template_id"`
	Cmdline     *string                   `json:"cmdline"`
	Variables   *map[string]string        `json:"variables"`
	Paused      *bool                     `json:"paused"`
}

func (r *groupRequest) change() groups.Change {
	return groups.Change{
		Name: r.Name, Description: r.Description, BootEntryID: r.BootEntryID.To, TemplateID: r.TemplateID.To, Cmdline: r.Cmdline,
		Variables: r.Variables, Paused: r.Paused,
	}
}
