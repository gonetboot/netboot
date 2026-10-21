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
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/middlewares/response"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/services/boot"
	"github.com/gonetboot/netboot/services/installs"
)

// BootScript answers iPXE, which asks what to do next.
//
// The answer is always a script, and its status always that all is well: of any other, iPXE
// shows no more than the number of an error. What a script says can be read on the console.
func (h *Handler) BootScript(c *gin.Context) { answer(c, h.script) }

// Refused is iPXE that comes back to say that it could not start what it was told to. It is sent on
// to the disk of the machine by another script, that says why on the console too.
func (h *Handler) Refused(c *gin.Context) { answer(c, h.refused) }

func answer(c *gin.Context, with func(*gin.Context) (string, error)) {
	script, err := with(c)
	if err != nil {
		script = boot.Trouble(response.Reason(c, err).Message)
	}
	if !isIPXE(c) {
		script = commented(script)
	}
	say(c, http.StatusOK, script)
}

func (h *Handler) refused(c *gin.Context) (string, error) {
	ctx := c.Request.Context()
	machine, err := h.installs.ByToken(ctx, c.Param("token"))
	if err != nil {
		return "", err
	}
	response.Note(c, "machine", machine.Name)
	said := machine.Name + " boots from its own disk."
	if looks(c) {
		return boot.OwnDisk(said), nil
	}
	number, _ := strconv.ParseUint(c.Query("error"), 0, 32) // What cannot be read is none.
	is := installs.Refusal{SecureBoot: c.Query("secure") == "01", Error: uint32(number)}
	why, err := h.installs.Refused(ctx, installs.Request{Machine: machine.ID, Token: machine.Token, From: address(c)}, is)
	if err != nil {
		return "", err
	}
	if is.Unsigned() {
		why += " Nobody that it trusts has signed that. Turn Secure Boot off in its firmware, or have it boot something else."
	}
	return boot.Trouble(said + " " + why), nil
}

func (h *Handler) script(c *gin.Context) (string, error) {
	text, given := c.GetQuery("mac")
	if !given {
		// So a DHCP server needs only the address of this server and the name of the file. iPXE
		// fills in the MAC of the card that it has just used.
		return "#!ipxe\nchain " + h.base(c) + "/boot.ipxe?mac=${netX/mac}\n", nil
	}
	mac, err := models.ParseMAC(text)
	if err != nil {
		return "", apierr.BadRequest("The address of this script ends in ?mac=${netX/mac}, where iPXE fills in a MAC. It came without one.")
	}
	response.Note(c, "mac", string(mac))
	ctx := c.Request.Context()
	machine, err := h.installs.ByMAC(ctx, mac)
	switch {
	case apierr.CodeOf(err) == apierr.CodeNotFound && looks(c):
		return stranger(mac), nil
	case apierr.CodeOf(err) == apierr.CodeNotFound:
		return stranger(mac), h.strangers.Note(ctx, mac, address(c))
	case err != nil:
		return "", err
	}

	response.Note(c, "machine", machine.Name)
	who := installs.Request{Machine: machine.ID, From: address(c), Look: looks(c)}
	told, err := h.installs.Boot(ctx, who, func() (string, error) {
		sent, err := h.sent(c, machine, nil)
		if err != nil {
			return "", err
		}
		return sent.Script(ctx)
	})
	switch why := machine.Name + " boots from its own disk. " + told.Why; {
	case err != nil:
		return "", err
	case told.Trouble:
		return boot.Trouble(why), nil
	case told.Script == "":
		return boot.OwnDisk(why), nil
	}
	return told.Script, nil
}

// stranger is for a machine that is not here, and is sent on. Most are: a machine asks each
// time it starts that has its network before its disk.
func stranger(mac models.MAC) string {
	return boot.OwnDisk(string(mac) + " boots from its own disk. Nobody has added it to Netboot.")
}

// isIPXE reports whether it is iPXE that asks. It is the only one that a script is for, and
// whatever else asks for one boots nothing with it.
func isIPXE(c *gin.Context) bool {
	return strings.Contains(c.GetHeader("User-Agent"), "iPXE")
}

// looks reports whether somebody only wants to know what a machine would be told.
func looks(c *gin.Context) bool { return c.Request.Method == http.MethodHead || !isIPXE(c) }

// commented is a script for whoever is not iPXE, to read. The installer of Debian must not
// make anything of it: it has the address from DHCP, takes what is there for its answers, and
// stops at the first line of it that is none.
func commented(script string) string {
	return "# This is for iPXE, which would be sent:\n#\n# " + strings.ReplaceAll(strings.TrimSpace(script), "\n", "\n# ") + "\n"
}
