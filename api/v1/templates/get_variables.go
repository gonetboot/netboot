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

package templates

import (
	"github.com/gin-gonic/gin"

	"github.com/gonetboot/netboot/middlewares"
	"github.com/gonetboot/netboot/middlewares/response"
	"github.com/gonetboot/netboot/services/plan"
	"github.com/gonetboot/netboot/services/variables"
)

// told is a value that some machines have. Without the role to read a secret, it is hidden.
type told struct {
	Value    string           `json:"value"`
	Hidden   bool             `json:"hidden"`
	From     variables.Source `json:"from"`
	Of       string           `json:"of"` // the group or the boot entry that says it, by its name
	Machines []string         `json:"machines"`
}

// GetVariables is what each machine has that gets one of them, by the names that the file says it
// with.
func (h *Handler) GetVariables(c *gin.Context) {
	id, ok := response.ID(c, "id")
	if !ok {
		return
	}
	if _, err := h.templates.Get(c.Request.Context(), id); err != nil {
		response.Fail(c, err)
		return
	}
	all, err := h.plans.Told(c.Request.Context(), id)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, toVariables(all, middlewares.SeesSecrets(c)))
}

func toVariables(all map[string][]plan.Told, secrets bool) map[string][]told {
	body := make(map[string][]told, len(all))
	for name, some := range all {
		hidden := variables.Secret(name) && !secrets
		for _, one := range some {
			if hidden {
				one.Value = ""
			}
			body[name] = append(body[name], told{one.Value, hidden, one.From, one.Of, one.Machines})
		}
	}
	return body
}
