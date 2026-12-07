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

// Package media is the systems that machines can boot from this server, and those that it can
// get. Everybody may look, and operators get them and remove them.
package media

import (
	"math"
	"time"

	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/media"
	"github.com/gonetboot/netboot/services/states"
)

// Handler answers for them.
type Handler struct{ media *media.Service }

// NewHandler makes one.
func NewHandler(service *media.Service) *Handler { return &Handler{media: service} }

// system is what a list says of one that is here, or on its way.
type system struct {
	ID      uint64      `json:"id"`
	Name    string      `json:"name"`
	Slug    string      `json:"slug"`
	System  string      `json:"system"` // as the catalogue calls it, or other
	Version string      `json:"version"`
	Arch    models.Arch `json:"arch"`
	Icon    string      `json:"icon"`
	life

	// What machines can have of it, and where that is from. While Files is 0, that is nothing.
	models.Origin
	Files int    `json:"files"`
	Bytes int64  `json:"bytes"`
	Note  string `json:"note"`

	// How it went the last time that somebody got it. Again is where that was to come from, when
	// it was here already.
	State  models.MediaState `json:"state"`
	Reason string            `json:"reason"`
	Again  *models.Origin    `json:"again"`
	progress
	StartedAt time.Time  `json:"started_at"`
	EndedAt   *time.Time `json:"ended_at"`

	BootEntry    *named `json:"boot_entry"`    // the one that came with it
	MachineCount int    `json:"machine_count"` // of those that boot it
}

// life is until when whoever makes a system mends it, and whether that is over.
type life struct {
	EndOfLife *string `json:"end_of_life"` // such as 2028-06-30, or nil when nobody has said
	Ended     bool    `json:"ended"`
}

func toLife(l media.Life) life {
	if l.EndOfLife.IsZero() {
		return life{}
	}
	return life{new(l.EndOfLife.Format(time.DateOnly)), l.Ended}
}

// progress is how far one is, or how far it came.
type progress struct {
	Came        int64 `json:"came"`      // in bytes
	All         int64 `json:"all"`       // or 0, when nobody knows
	Unpacking   bool  `json:"unpacking"` // all of it came, and these two are about what is in it
	SecondsLeft *int  `json:"seconds_left"`
	// WaitingFor is the machines that still install from what is here. What came takes its place
	// when they are done.
	WaitingFor []string `json:"waiting_for"`
}

func toSystem(s *media.System) system {
	row := system{
		ID: s.ID, Name: s.Name, Slug: s.Slug, System: s.System, Version: s.Version, Arch: s.Arch, Icon: s.Icon, life: toLife(s.Life),
		Origin: s.Origin.Shown(), Files: s.Files, Bytes: s.Bytes, Note: s.Note,
		State: s.State, Reason: s.Reason, Came: s.Came, All: s.All, WaitingFor: []string{}, StartedAt: s.StartedAt, EndedAt: s.EndedAt,
		MachineCount: len(s.Machines),
	}
	if s.EntryID != nil {
		row.BootEntry = &named{ID: *s.EntryID, Name: s.EntryName}
	}
	if s.Again != nil {
		row.Again = new(s.Again.Shown())
	}
	if now := s.Progress; now != nil {
		row.Came, row.All, row.Unpacking = now.Came, now.All, now.Unpacking
		row.WaitingFor = append(row.WaitingFor, now.WaitingFor...)
		if now.Left > 0 {
			row.SecondsLeft = new(int(math.Ceil(now.Left.Seconds())))
		}
	}
	return row
}

// inUse is one of them, with whatever keeps it from being removed, and with the boot entries
// that go when it is.
type inUse struct {
	system

	Machines    []states.Machine `json:"machines"`
	Groups      []named          `json:"groups"`
	BootEntries []named          `json:"boot_entries"`
}

type named struct {
	ID   uint64 `json:"id"`
	Name string `json:"name"`
}

func toInUse(s *media.System) inUse {
	row := inUse{
		system: toSystem(s), Machines: append([]states.Machine{}, s.Machines...),
		Groups: make([]named, len(s.Groups)), BootEntries: make([]named, len(s.Entries)),
	}
	for i, group := range s.Groups {
		row.Groups[i] = named{ID: group.ID, Name: group.Name}
	}
	for i, entry := range s.Entries {
		row.BootEntries[i] = named{ID: entry.ID, Name: entry.Name}
	}
	return row
}

// from is where one is to come from.
type from struct {
	Source models.MediaSource `json:"source"`
	From   string             `json:"from"`  // the address, or what the image is called
	Bytes  int64              `json:"bytes"` // of an image that is going to be uploaded
}

func (f from) from() media.From { return media.From{Source: f.Source, What: f.From, Bytes: f.Bytes} }
