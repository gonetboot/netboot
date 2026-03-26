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

package events

import (
	"slices"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/middlewares/response"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/history"
)

// GetEvents sends the last of what happened, the newest first: to one machine with
// ?machine_id=, to those that are in a group with ?group_id=, and only what is of a ?kind=, of
// which there can be several. With ?before= it goes on from an event.
func (h *Handler) GetEvents(c *gin.Context) {
	look, err := lookOf(c)
	if err != nil {
		response.Fail(c, err)
		return
	}
	found, more, err := h.history.Read(c.Request.Context(), look)
	if err != nil {
		response.Fail(c, err)
		return
	}
	body := part{Items: make([]event, len(found))}
	for i := range found {
		body.Items[i] = toEvent(&found[i])
	}
	if more {
		body.Next = &found[len(found)-1].ID
	}
	response.OK(c, body)
}

// lookOf reads what somebody looks for. What cannot be read is refused: they would otherwise
// be sent everything, and take it for what they asked for.
func lookOf(c *gin.Context) (look history.Look, err error) {
	look.Limit, _ = response.PageOf(c)
	for _, of := range []struct {
		name string
		id   *uint64
	}{{"machine_id", &look.MachineID}, {"group_id", &look.GroupID}, {"before", &look.Before}} {
		text, given := c.GetQuery(of.name)
		if !given {
			continue
		}
		if *of.id, err = strconv.ParseUint(text, 10, 63); err != nil || *of.id == 0 {
			return look, apierr.BadRequest("%q can’t be the %s, which is a number above 0.", text, of.name)
		}
	}
	for _, text := range c.QueryArray("kind") {
		kind := models.EventKind(text)
		if !slices.Contains(history.Kinds, kind) {
			return look, apierr.BadRequest("Nothing that happens is of the kind %q. It can be one of %s.", text, kinds())
		}
		look.Kinds = append(look.Kinds, kind)
	}
	return look, nil
}

func kinds() string {
	all := make([]string, len(history.Kinds))
	for i, kind := range history.Kinds {
		all[i] = string(kind)
	}
	return strings.Join(all, ", ")
}
