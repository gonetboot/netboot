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
	"math"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/db"
	"github.com/gonetboot/netboot/middlewares/response"
)

// lookedBack is how many days that is for.
const lookedBack = 30

type installs struct {
	Days []day `json:"days"` // the last of which is today
	// UsualMinutes is about how long one took that went well, and nothing when none did.
	UsualMinutes *int `json:"usual_minutes"`
}

type day struct {
	Date     string `json:"date"`
	Finished int    `json:"finished"`
	Stopped  int    `json:"stopped"`
}

// GetInstalls is how many installs ended on each of the last 30 days. When a day begins is
// not the same everywhere, so whoever asks says where that is, as in time_zone=Europe/Berlin.
func (h *Handler) GetInstalls(c *gin.Context) {
	name := c.Query("time_zone")
	zone, err := time.LoadLocation(name)
	if err != nil {
		response.Fail(c, apierr.BadRequest("%q is no time zone. One is called as in America/New_York.", name))
		return
	}
	went, err := h.history.Installs(c.Request.Context(), db.Now().In(zone), lookedBack)
	if err != nil {
		response.Fail(c, err)
		return
	}
	body := installs{Days: make([]day, len(went.Days))}
	for i, one := range went.Days {
		body.Days[i] = day(one)
	}
	if went.Usual > 0 {
		body.UsualMinutes = new(max(1, int(math.Round(went.Usual.Minutes()))))
	}
	response.OK(c, body)
}
