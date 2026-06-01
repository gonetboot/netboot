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

// Package search finds machines by their name, MAC or address, and everything else by its
// name, for whoever writes a part of it into the field at the head of a page.
package search

import (
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/search"
	"github.com/gonetboot/netboot/services/states"
)

// Handler answers for it.
type Handler struct{ search *search.Service }

// NewHandler makes one.
func NewHandler(service *search.Service) *Handler { return &Handler{search: service} }

// found is what fits what somebody wrote, a part for each kind that there is.
type found struct {
	Machines    part[machine]   `json:"machines"`
	Groups      part[group]     `json:"groups"`
	Networks    part[network]   `json:"networks"`
	BootEntries part[bootEntry] `json:"boot_entries"`
	Templates   part[template]  `json:"templates"`
	Snippets    part[snippet]   `json:"snippets"`
}

// part is those of a kind that fit best, and how many there are.
type part[T any] struct {
	Count int `json:"count"`
	Items []T `json:"items"`
}

func toPart[From, To any](of search.Found[From], to func(*From) To) part[To] {
	p := part[To]{Count: of.Count, Items: make([]To, len(of.First))}
	for i := range of.First {
		p.Items[i] = to(&of.First[i])
	}
	return p
}

type machine struct {
	states.Machine
	// MAC is there only for one that was found by it.
	MAC     models.MAC `json:"mac"`
	Address string     `json:"address"`
}

func toMachine(m *search.Machine) machine {
	return machine{Machine: m.Machine, MAC: m.MAC, Address: m.Address}
}

type group struct {
	ID   uint64 `json:"id"`
	Name string `json:"name"`
	// Machines is the first of those that are in it, and Count how many are.
	Count    int              `json:"count"`
	Machines []states.Machine `json:"machines"`
}

// inFolder is how many machines the picture of a group has room for.
const inFolder = 9

func toGroup(g *search.Group) group {
	first := g.Machines[:min(len(g.Machines), inFolder)]
	return group{ID: g.ID, Name: g.Name, Count: len(g.Machines), Machines: append([]states.Machine{}, first...)}
}

type network struct {
	ID     uint64        `json:"id"`
	Name   string        `json:"name"`
	Subnet models.Subnet `json:"subnet"`
}

func toNetwork(n *models.Network) network {
	return network{ID: n.ID, Name: n.Name, Subnet: n.Subnet}
}

type bootEntry struct {
	ID     uint64        `json:"id"`
	Name   string        `json:"name"`
	Icon   string        `json:"icon"`
	Method models.Method `json:"method"`
}

func toBootEntry(e *models.BootEntry) bootEntry {
	return bootEntry{ID: e.ID, Name: e.Name, Icon: e.Icon, Method: e.Method}
}

type template struct {
	ID     uint64        `json:"id"`
	Name   string        `json:"name"`
	Format models.Format `json:"format"`
	// System is whose installer reads it, by the name of a picture, where anything says so.
	System string `json:"system"`
}

func toTemplate(t *search.Template) template {
	return template{ID: t.ID, Name: t.Name, Format: t.Format, System: t.System}
}

type snippet struct {
	ID     uint64        `json:"id"`
	Name   string        `json:"name"`
	Format models.Format `json:"format"`
}

func toSnippet(s *models.Snippet) snippet { return snippet{ID: s.ID, Name: s.Name, Format: s.Format} }
