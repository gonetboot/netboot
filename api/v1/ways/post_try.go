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

package ways

import (
	"github.com/gin-gonic/gin"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/middlewares/response"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/accounts"
	"github.com/gonetboot/netboot/services/signin"
	service "github.com/gonetboot/netboot/services/ways"
)

type tryRequest struct {
	Settings map[string]string `json:"settings"` // those that are not to be as they were saved

	// Somebody to try a directory with. With a password it is seen whether that is right.
	Username string `json:"username"`
	Password string `json:"password"`
}

type tried struct {
	Steps []step `json:"steps"`
	Good  bool   `json:"good"`
	Says  string `json:"says"`
}

type step struct {
	Name   string       `json:"name"`
	State  signin.State `json:"state"`
	Title  string       `json:"title"`
	Detail string       `json:"detail"`
}

// PostTry tries a way as it would be with some settings, and changes nothing.
func (h *Handler) PostTry(c *gin.Context) {
	source, ok := h.of(c)
	if !ok {
		return
	}
	var req tryRequest
	if !response.Bind(c, &req) {
		return
	}
	is, err := h.try(c, source, req)
	if err != nil {
		response.Fail(c, err)
		return
	}
	body := tried{Steps: []step{}, Good: is.Good, Says: is.Says}
	for _, one := range is.Steps {
		body.Steps = append(body.Steps, step(one))
	}
	response.OK(c, body)
}

func (h *Handler) try(c *gin.Context, source models.Source, req tryRequest) (*service.Tried, error) {
	ctx, changes := c.Request.Context(), h.ways.Reached(source, req.Settings, h.address(c))
	if source != models.SourceDirectory && (req.Username != "" || req.Password != "") {
		return nil, apierr.BadRequest("Only a directory can be tried with somebody’s name. People sign in at the others themselves.")
	}
	switch source {
	case models.SourceOIDC:
		return h.ways.TryOIDC(ctx, changes)
	case models.SourceSAML:
		return h.ways.TrySAML(ctx, changes)
	}
	// Whoever is signed in here could otherwise guess at the passwords of others for as long as
	// they like.
	from := accounts.Client{Address: c.ClientIP()}
	if req.Password != "" {
		if err := h.accounts.TakeTry(from); err != nil {
			return nil, err
		}
	}
	is, err := h.ways.TryDirectory(ctx, changes, req.Username, req.Password, h.accounts)
	if req.Password != "" {
		went := signin.NotReached
		if err == nil {
			went = is.Steps.Of("password")
		}
		h.accounts.EndTry(from, went)
	}
	return is, err
}
