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

package middlewares

import (
	"net/netip"
	"slices"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/middlewares/response"
)

// MayBoot refuses what machines boot from to whoever is at an address that may not have it. A
// machine that boots has no account to sign in with, so there is nothing else to tell it by. It
// goes by the address that TrustProxies has settled on.
func MayBoot(may func(from netip.Addr) bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		if from, _ := addressIn(c.Request.RemoteAddr); !may(from) {
			response.Fail(c, apierr.Forbidden("This address may not boot from here. The settings say who may, under Network boot."))
		}
	}
}

// keyMachines is there in a request for something that is for machines.
const keyMachines = "netboot.machines"

// ForMachines says so of what is behind it, for the log.
func ForMachines() gin.HandlerFunc { return func(c *gin.Context) { c.Set(keyMachines, true) } }

// firmware is what the programs call themselves that a machine boots with, up to the one that
// installs it. What that fetches is like any other request: it can be thousands of packages.
var firmware = []string{"UefiHttpBoot", "iPXE", "GRUB", "netboot-fetch"}

// boots reports whether a request is of a machine that boots. That is each for its boot script,
// for its answers and for how it went, and the files that it cannot start without. An image that
// it reads as if it was a disc in a drive is asked for in thousands of parts, which are not.
func boots(c *gin.Context) bool {
	if !c.GetBool(keyMachines) {
		return false
	}
	if !strings.HasPrefix(c.FullPath(), "/media/") {
		return true
	}
	program := c.GetHeader("User-Agent")
	return c.GetHeader("Range") == "" && slices.ContainsFunc(firmware, func(name string) bool { return strings.Contains(program, name) })
}
