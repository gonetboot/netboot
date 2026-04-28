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

package auth

import (
	"github.com/gin-gonic/gin"

	"github.com/gonetboot/netboot/middlewares"
	"github.com/gonetboot/netboot/middlewares/response"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/ways"
)

type door struct {
	Setup setup `json:"setup"`
	Ways  []way `json:"ways"`
	// Refused is why somebody is back from their provider and not signed in. It is said once.
	Refused *ways.Refusal `json:"refused"`
	// Me is null while nobody is signed in, which is an answer here and no error.
	Me *me `json:"me"`
}

type setup struct {
	// Needed is so while nobody has an account here.
	Needed bool `json:"needed"`
	// Open is whether the first one can be made now. It closes a while after a start.
	Open bool `json:"open"`
}

// way is one to sign in with an account from elsewhere, which has a button of its own.
type way struct {
	Kind models.Source `json:"kind"`
	Name string        `json:"name"` // what the button says
}

// GetAuth is what a browser has to know before it can show any page: whether this server is
// set up, how people sign in to it, and who is signed in.
func (h *Handler) GetAuth(c *gin.Context) {
	state, err := h.accounts.Setup(c.Request.Context())
	if err != nil {
		response.Fail(c, err)
		return
	}
	visitor, err := middlewares.Visitor(c, h.accounts)
	if err != nil {
		response.Fail(c, err)
		return
	}
	body := door{Setup: setup(state), Ways: []way{}}
	for _, one := range h.ways.Buttons() {
		body.Ways = append(body.Ways, way{Kind: one.Source, Name: one.Button})
	}
	if refused, err := h.ways.OpenRefusal(middlewares.TakeRefusal(c)); err == nil {
		body.Refused = &refused
	}
	if visitor != nil {
		who := toMe(visitor)
		body.Me = &who
	}
	response.OK(c, body)
}
