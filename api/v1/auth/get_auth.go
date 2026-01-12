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
)

type door struct {
	Setup setup `json:"setup"`
	// Me is null while nobody is signed in, which is an answer here and no error.
	Me *me `json:"me"`
}

type setup struct {
	// Needed is so while nobody has an account here.
	Needed bool `json:"needed"`
	// Open is whether the first one can be made now. It closes a while after a start.
	Open bool `json:"open"`
}

// GetAuth is what a browser has to know before it can show any page: whether this server is
// set up, and who is signed in.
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
	body := door{Setup: setup(state)}
	if visitor != nil {
		who := toMe(visitor)
		body.Me = &who
	}
	response.OK(c, body)
}
