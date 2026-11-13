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

// Package drivers answers for the drivers that Windows is given beside its own.
package drivers

import (
	"time"

	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/drivers"
	"github.com/gonetboot/netboot/services/media"
)

// Handler answers for them.
type Handler struct {
	drivers *drivers.Store
	media   *media.Service
}

// NewHandler makes one. The media know how much room there is.
func NewHandler(store *drivers.Store, media *media.Service) *Handler { return &Handler{store, media} }

// driver is one of them.
type driver struct {
	ID       string       `json:"id"`
	Name     string       `json:"name"`
	File     string       `json:"file"`
	Maker    string       `json:"maker"`
	Kind     drivers.Kind `json:"kind"`
	Bytes    int64        `json:"bytes"`
	Variants []variant    `json:"variants"`
}

// variant is a driver as it is for one Windows, by its build, and for those after it.
type variant struct {
	Since   int           `json:"since"`
	Arches  []models.Arch `json:"arches"`
	Version string        `json:"version"`
	Date    *string       `json:"date"`
	Bytes   int64         `json:"bytes"`
}

func shown(all []drivers.Driver) []driver {
	list := make([]driver, len(all))
	for i, d := range all {
		one := driver{ID: d.ID, Name: d.Title, File: d.Name, Maker: d.Maker, Kind: d.Kind, Variants: make([]variant, len(d.Variants))}
		for n, v := range d.Variants {
			one.Variants[n] = variant{Since: v.Since, Arches: v.Arches, Version: v.Version, Bytes: v.Bytes}
			if !v.Date.IsZero() {
				one.Variants[n].Date = new(v.Date.Format(time.DateOnly))
			}
			one.Bytes += v.Bytes
		}
		list[i] = one
	}
	return list
}
