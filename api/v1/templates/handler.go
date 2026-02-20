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

// Package templates is the answer files, for whoever wants to look at them.
package templates

import (
	"time"

	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/templates"
)

// Handler answers for them.
type Handler struct{ templates *templates.Service }

// NewHandler makes one.
func NewHandler(service *templates.Service) *Handler { return &Handler{templates: service} }

// template is what a list says of one.
type template struct {
	ID        uint64        `json:"id"`
	Name      string        `json:"name"`
	Comment   string        `json:"comment"`
	Format    models.Format `json:"format"`
	UpdatedAt time.Time     `json:"updated_at"`
}
