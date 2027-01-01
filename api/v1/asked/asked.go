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

// Package asked is the answer to somebody who asks machines to boot something: how many of
// them will, and which will not. It has no address of its own. Those of a group have one to
// ask them all, and there is one for any machines.
package asked

import (
	"github.com/gin-gonic/gin"

	"github.com/gonetboot/netboot/middlewares/response"
	"github.com/gonetboot/netboot/services/installs"
)

type asked struct {
	Asked    int        `json:"asked"`
	NotAsked []notAsked `json:"not_asked"`
}

type notAsked struct {
	ID   uint64 `json:"id"`
	Name string `json:"name"`
	Why  string `json:"why"`
}

// Show answers with it.
func Show(c *gin.Context, count int, not []installs.NotAsked) {
	a := asked{Asked: count, NotAsked: make([]notAsked, len(not))}
	for i, machine := range not {
		a.NotAsked[i] = notAsked(machine)
	}
	response.OK(c, a)
}
