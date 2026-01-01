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

package widgets

import (
	"github.com/gin-gonic/gin"

	"github.com/gonetboot/netboot/middlewares/response"
	"github.com/gonetboot/netboot/services/widgets"
)

// GetWidgets returns a page of widgets.
func (h *Handler) GetWidgets(c *gin.Context) {
	limit, offset := response.PageParams(c)

	items, total, err := h.svc.List(c.Request.Context(), widgets.ListOptions{
		Search: c.Query("search"),
		Limit:  limit,
		Offset: offset,
	})
	if err != nil {
		response.Fail(c, err)
		return
	}

	out := make([]widgetResponse, 0, len(items))
	for _, w := range items {
		out = append(out, toResponse(w))
	}
	response.Paginated(c, out, total, limit, offset)
}
