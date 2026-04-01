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

package groups

import "github.com/gin-gonic/gin"

// RegisterRoutes adds the addresses.
func RegisterRoutes(viewer, operator *gin.RouterGroup, h *Handler) {
	viewer.GET("/groups", h.GetGroups)
	viewer.GET("/groups/:id", h.GetGroup)
	operator.POST("/groups", h.PostGroup)
	operator.PATCH("/groups/:id", h.PatchGroup)
	operator.DELETE("/groups/:id", h.DeleteGroup)

	operator.POST("/groups/:id/install", h.PostInstall)
	operator.POST("/groups/:id/start", h.PostStart)
	operator.POST("/groups/:id/own-disk", h.PostOwnDisk)
}
