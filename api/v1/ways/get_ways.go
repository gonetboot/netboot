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

	"github.com/gonetboot/netboot/middlewares/response"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/accounts"
)

type overview struct {
	KeptHere people `json:"kept_here"` // whoever has their password on this server
	Ways     []used `json:"ways"`

	// EncryptedWith is where the key is that saved passwords are sealed with, or null while
	// there are none.
	EncryptedWith *string `json:"encrypted_with"`
}

// used is a way with whoever has come by it.
type used struct {
	way

	People people `json:"people"`
}

// people is the first few of some, and how many there are.
type people struct {
	Names []string `json:"names"`
	Total int64    `json:"total"`
}

func newPeople(some accounts.People) people {
	is := people{Names: []string{}, Total: some.Total}
	is.Names = append(is.Names, some.Names...)
	return is
}

// GetWays is every way to sign in, with who uses it and how it does.
func (h *Handler) GetWays(c *gin.Context) {
	for _, one := range h.ways.All() {
		h.ways.Look(one.Source)
	}
	h.sendAll(c)
}

func (h *Handler) sendAll(c *gin.Context) {
	from, err := h.accounts.BySource(c.Request.Context())
	if err != nil {
		response.Fail(c, err)
		return
	}
	body := overview{KeptHere: newPeople(from[models.SourceLocal])}
	for _, one := range h.ways.All() {
		body.Ways = append(body.Ways, used{way: newWay(one), People: newPeople(from[one.Source])})
	}
	if where, there := h.ways.EncryptedWith(); there {
		body.EncryptedWith = &where
	}
	response.OK(c, body)
}
