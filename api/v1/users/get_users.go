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

package users

import (
	"github.com/gin-gonic/gin"

	"github.com/gonetboot/netboot/middlewares/response"
)

// GetUsers is a part of everybody, by name.
func (h *Handler) GetUsers(c *gin.Context) {
	limit, offset := response.PageOf(c)
	rows, total, err := h.accounts.Users(c.Request.Context(), limit, offset)
	if err != nil {
		response.Fail(c, err)
		return
	}
	items := make([]user, len(rows))
	for i := range rows {
		items[i] = toUser(&rows[i])
	}
	response.Paginated(c, items, total, limit, offset)
}
