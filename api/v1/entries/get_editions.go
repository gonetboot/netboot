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

package entries

import (
	"github.com/gin-gonic/gin"

	"github.com/gonetboot/netboot/middlewares/response"
)

// edition is one of the systems that an image of Windows can install.
type edition struct {
	// Number is its place in the image, and Key the word for it that a choice is kept as.
	Number int    `json:"number"`
	Key    string `json:"key"`
	Title  string `json:"title"`
}

// GetEditions is what an entry can install, which one image of Windows has several of. There
// are none where it boots something else, or its image is not on this server.
func (h *Handler) GetEditions(c *gin.Context) {
	id, ok := response.ID(c, "id")
	if !ok {
		return
	}
	entry, err := h.entries.Get(c.Request.Context(), id)
	if err != nil {
		response.Fail(c, err)
		return
	}
	found, err := h.editions(entry.Files["boot.wim"])
	if err != nil {
		response.Fail(c, err)
		return
	}
	editions := make([]edition, len(found))
	for i, one := range found {
		editions[i] = edition{Number: one.Number, Key: one.Key, Title: one.Title}
	}
	response.Items(c, editions)
}
