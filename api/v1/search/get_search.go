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

package search

import (
	"github.com/gin-gonic/gin"

	"github.com/gonetboot/netboot/middlewares/response"
)

// GetSearch is what has ?q= in its name, and machines that have it in a MAC or an address.
func (h *Handler) GetSearch(c *gin.Context) {
	all, err := h.search.For(c.Request.Context(), c.Query("q"))
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, found{
		Machines:    toPart(all.Machines, toMachine),
		Groups:      toPart(all.Groups, toGroup),
		Networks:    toPart(all.Networks, toNetwork),
		BootEntries: toPart(all.BootEntries, toBootEntry),
		Templates:   toPart(all.Templates, toTemplate),
		Snippets:    toPart(all.Snippets, toSnippet),
	})
}
