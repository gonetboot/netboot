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

// Package events is what happened to machines, for everybody to read.
package events

import (
	"time"

	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/history"
	"github.com/gonetboot/netboot/services/states"
)

// Handler answers for it.
type Handler struct{ history *history.Service }

// NewHandler makes one.
func NewHandler(service *history.Service) *Handler { return &Handler{history: service} }

// event is something that happened.
type event struct {
	ID   uint64           `json:"id"`
	At   time.Time        `json:"at"`
	Kind models.EventKind `json:"kind"`

	// Machine is as it is now, and nothing for one that nobody has added: that is known by its
	// MAC, which is only said then.
	Machine *states.Machine `json:"machine"`
	MAC     models.MAC      `json:"mac"`
	Address models.IP       `json:"address"`

	Person  string `json:"person"`
	System  string `json:"system"`
	Detail  string `json:"detail"`
	Seconds int    `json:"seconds"`
}

func toEvent(e *history.Event) event {
	return event{
		ID: e.ID, At: e.At, Kind: e.Kind, Machine: e.Machine, MAC: e.MAC, Address: e.Address,
		Person: e.Person, System: e.System, Detail: e.Detail, Seconds: e.Seconds,
	}
}

// part is a few of them. Next is what ?before= takes to go on from there, and nothing when
// these were the first that happened.
type part struct {
	Items []event `json:"items"`
	Next  *uint64 `json:"next"`
}
