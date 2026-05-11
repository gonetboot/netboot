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

package networks

import (
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/middlewares/response"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/networks"
)

// mostFree is how many addresses are told at once, which is one for each machine that can be
// added at a time.
const mostFree = 1000

// GetFree is the next address that nobody has, or as many of them as ?count= says: with
// ?group_id= beside those of the machines in a group, and with ?after= beyond another one.
func (h *Handler) GetFree(c *gin.Context) {
	id, ok := response.ID(c, "id")
	if !ok {
		return
	}
	near, err := nearOf(c)
	if err != nil {
		response.Fail(c, err)
		return
	}
	count := 1
	if n, err := strconv.Atoi(c.Query("count")); err == nil && n > 0 {
		count = min(n, mostFree)
	}
	free, err := h.networks.Free(c.Request.Context(), id, near, count)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.Items(c, free)
}

func nearOf(c *gin.Context) (near networks.Near, err error) {
	if text, given := c.GetQuery("group_id"); given {
		if near.GroupID, err = strconv.ParseUint(text, 10, 63); err != nil {
			return near, apierr.BadRequest("%q can’t be the group_id, which is a number.", text)
		}
	}
	if text, given := c.GetQuery("after"); given {
		addr, err := models.ParseIP(text)
		if err != nil {
			return near, apierr.BadRequest("%q can’t be the address to go on after, such as 10.20.0.21.", text)
		}
		near.After = addr.Addr
	}
	return near, nil
}
