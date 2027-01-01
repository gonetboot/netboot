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

package networks

import "github.com/gin-gonic/gin"

// RegisterRoutes adds the addresses.
func RegisterRoutes(viewer, operator *gin.RouterGroup, h *Handler) {
	viewer.GET("/networks", h.GetNetworks)
	operator.POST("/networks", h.PostNetwork)
	viewer.GET("/networks/:id", h.GetNetwork)
	operator.PATCH("/networks/:id", h.PatchNetwork)
	operator.DELETE("/networks/:id", h.DeleteNetwork)
	viewer.GET("/networks/:id/free", h.GetFree)
	operator.DELETE("/networks/:id/leases/:lease_id", h.DeleteLease)
}
