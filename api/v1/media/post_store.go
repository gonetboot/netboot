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

package media

import (
	"github.com/gin-gonic/gin"

	"github.com/gonetboot/netboot/middlewares/response"
)

// PostStore gets the newest list of what there is to get, from where Netboot publishes it. New is
// what was not in the last one.
func (h *Handler) PostStore(c *gin.Context) {
	added, err := h.media.Newest(c.Request.Context())
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, struct {
		Updated string   `json:"updated"`
		New     []string `json:"new"`
	}{h.updated(), added})
}
