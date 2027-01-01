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

package sessions

import (
	"github.com/gin-gonic/gin"

	"github.com/gonetboot/netboot/middlewares"
	"github.com/gonetboot/netboot/middlewares/response"
)

// GetSessions is where whoever asks is signed in, by which they see one that is not theirs.
func (h *Handler) GetSessions(c *gin.Context) {
	who := middlewares.Caller(c)
	rows, err := h.accounts.Sessions(c.Request.Context(), who)
	if err != nil {
		response.Fail(c, err)
		return
	}
	items := make([]session, len(rows))
	for i, row := range rows {
		items[i] = session{
			ID: row.ID, Browser: row.Browser, Address: row.Address, Current: row.ID == who.Session.ID,
			CreatedAt: row.CreatedAt, LastSeenAt: row.LastSeenAt, ExpiresAt: row.ExpiresAt,
		}
	}
	response.Items(c, items)
}
