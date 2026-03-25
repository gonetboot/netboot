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
