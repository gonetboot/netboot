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

// Package strangers is the machines that asked to boot and that nobody has added: everybody may
// look, and operators take one off the list. To add it does so as well.
package strangers

import (
	"time"

	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/strangers"
)

// Handler answers for them.
type Handler struct{ strangers *strangers.Service }

// NewHandler makes one.
func NewHandler(service *strangers.Service) *Handler { return &Handler{strangers: service} }

// stranger is one of them: its MAC, where it asked from, and how often it did.
type stranger struct {
	MAC     models.MAC `json:"mac"`
	Address models.IP  `json:"address"`
	Times   int        `json:"times"`
	FirstAt time.Time  `json:"first_at"`
	LastAt  time.Time  `json:"last_at"`
}
