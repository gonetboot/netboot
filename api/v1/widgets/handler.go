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

// Package widgets serves the widget endpoints.
//
// One file per endpoint, named for the method and resource (get_widgets.go,
// post_widget.go). handler.go holds the Handler, the request and response
// shapes, and nothing else; routes.go holds the paths.
package widgets

import (
	"time"

	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/widgets"
)

// Handler serves the widget endpoints.
type Handler struct {
	svc *widgets.Service
}

// NewHandler returns a handler over the widget service.
func NewHandler(svc *widgets.Service) *Handler { return &Handler{svc: svc} }

// widgetResponse is what the API publishes about a widget.
//
// A separate type from the model, so adding a column never publishes it by
// accident.
type widgetResponse struct {
	ID          uint64    `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

func toResponse(w models.Widget) widgetResponse {
	return widgetResponse{
		ID:          w.ID,
		Name:        w.Name,
		Description: w.Description,
		CreatedAt:   w.CreatedAt,
		UpdatedAt:   w.UpdatedAt,
	}
}

// widgetRequest is the body of a create or an update.
//
// The binding tags are the first line of validation, and the service is the
// second: a tag cannot express "unique", and the service is also called from
// places that are not HTTP.
type widgetRequest struct {
	Name        string `json:"name"        binding:"required,max=255"`
	Description string `json:"description" binding:"max=4096"`
}

func (r widgetRequest) toInput() widgets.Input {
	return widgets.Input{Name: r.Name, Description: r.Description}
}
