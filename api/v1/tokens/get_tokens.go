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

package tokens

import (
	"github.com/gin-gonic/gin"

	"github.com/gonetboot/netboot/middlewares"
	"github.com/gonetboot/netboot/middlewares/response"
)

// GetTokens is the tokens of whoever asks, with those that no longer work.
func (h *Handler) GetTokens(c *gin.Context) {
	rows, err := h.accounts.Tokens(c.Request.Context(), middlewares.Caller(c))
	if err != nil {
		response.Fail(c, err)
		return
	}
	items := make([]token, len(rows))
	for i := range rows {
		items[i] = toToken(&rows[i])
	}
	response.Items(c, items)
}
