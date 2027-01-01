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

package boot

import (
	"net/http"
	"regexp"

	"github.com/gin-gonic/gin"

	"github.com/gonetboot/netboot/services/installs"
)

// Done is an installer that says it is done, and onto which disk if it knows. The machine
// starts from there from now on, and this address is its own no more.
func (h *Handler) Done(c *gin.Context) {
	machine, ok := h.machine(c)
	if !ok {
		return
	}
	onto := c.Query("root")
	if !disk.MatchString(onto) {
		onto = ""
	}
	who := installs.Request{Machine: machine.ID, Token: machine.Token, From: address(c)}
	if err := h.installs.Finished(c.Request.Context(), who, onto); err != nil {
		refuse(c, err)
		return
	}
	say(c, http.StatusOK, "netboot: "+machine.Name+" boots from its own disk from now on.\n")
}

// disk is what an installer can call the one that it wrote to: a device of Linux, or the
// number that Windows has for it.
var disk = regexp.MustCompile(`^(/dev/[A-Za-z0-9/_.:-]{1,128}|disk [0-9]{1,3})$`)

// Failed is an installer that says it cannot go on, and why if it knows.
func (h *Handler) Failed(c *gin.Context) {
	machine, ok := h.machine(c)
	if !ok {
		return
	}
	who := installs.Request{Machine: machine.ID, Token: machine.Token, From: address(c)}
	if err := h.installs.Stopped(c.Request.Context(), who, c.Query("reason")); err != nil {
		refuse(c, err)
		return
	}
	say(c, http.StatusOK, "netboot: it is written down that "+machine.Name+" was not installed.\n")
}
