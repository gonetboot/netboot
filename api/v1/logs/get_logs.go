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

package logs

import (
	"log/slog"

	"github.com/gin-gonic/gin"

	"github.com/gonetboot/netboot/middlewares"
	"github.com/gonetboot/netboot/middlewares/response"
	"github.com/gonetboot/netboot/services/logbook"
)

// most is how many lines are sent at once. Somebody who wants an older one looks for it.
const most = 300

// GetLogs sends the newest lines, newest first: only warnings and errors with ?level=warn, only
// what machines do while they boot with ?boots=true, those that say something with ?search=, and
// other requests too with ?requests=true.
func (h *Handler) GetLogs(c *gin.Context) {
	look := logbook.Look{
		Level: slog.LevelDebug, Search: c.Query("search"), Without: middlewares.LineOfRequest, Boots: c.Query("boots") == "true", Limit: most,
	}
	if c.Query("level") == "warn" {
		look.Level = slog.LevelWarn
	}
	if c.Query("requests") == "true" {
		look.Without = ""
	}
	found, bad := h.book.Lines(look)
	body := lines{Items: make([]line, len(found)), Bad: bad}
	for i, l := range found {
		body.Items[i] = line{ID: l.Number, At: l.At, Level: logbook.LevelName(l.Level), Message: l.Message, Details: l.Details}
	}
	response.OK(c, body)
}
