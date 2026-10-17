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

	"github.com/gin-gonic/gin"
)

// RegisterRoutes adds the addresses.
//
// Somebody has to type the first one into the DHCP server of their network, so it is short and
// called like the file that it asks for. The others are only ever in what this server sends.
func RegisterRoutes(r *gin.RouterGroup, h *Handler) {
	reads := []string{http.MethodGet, http.MethodHead}
	r.Match(reads, "/boot.ipxe", h.BootScript)

	answers := r.Group("/autoinstall/:token")
	answers.Match(reads, "", h.AnswerFile)

	// The installer of Ubuntu asks through cloud-init, which takes the address of a folder. It
	// wants all four of these, and asks again and again for one that is not there.
	answers.Match(reads, "/user-data", h.AnswerFile)
	answers.Match(reads, "/meta-data", h.MetaData)
	answers.Match(reads, "/network-config", h.Nothing)
	answers.Match(reads, "/vendor-data", h.Nothing)

	answers.Match(reads, "/netboot.apkovl.tar.gz", h.Overlay)

	answers.Match(reads, "/winpeshl.ini", h.StartWith)
	answers.Match(reads, "/install.cmd", h.InstallCmd)
	answers.Match(reads, "/netboot-fetch.exe", h.Fetcher)
	answers.Match(reads, "/netboot-drivers.zip", h.Drivers)

	// These change something, and take GET as well: not every installer has a program that can
	// send anything else.
	reports, tells := r.Group("/install/:token"), []string{http.MethodGet, http.MethodPost}
	reports.Match(tells, "/done", h.Done)
	reports.Match(tells, "/failed", h.Failed)
	reports.Match(reads, "/refused", h.Refused)
}
