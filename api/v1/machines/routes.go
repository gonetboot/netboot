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

package machines

import "github.com/gin-gonic/gin"

// RegisterRoutes adds the addresses.
func RegisterRoutes(viewer, operator *gin.RouterGroup, h *Handler) {
	viewer.GET("/machines", h.GetMachines)
	viewer.GET("/machines/:id", h.GetMachine)
	operator.GET("/machines/:id/preview", h.GetPreview)
	operator.POST("/machines", h.PostMachine)
	operator.POST("/machines/several", h.PostSeveral)
	operator.PATCH("/machines/:id", h.PatchMachine)
	operator.DELETE("/machines/:id", h.DeleteMachine)
	operator.POST("/machines/:id/did-finish", h.PostDidFinish)

	// These are about as many machines as are named.
	operator.POST("/machines/install", h.PostInstall)
	operator.POST("/machines/start", h.PostStart)
	operator.POST("/machines/own-disk", h.PostOwnDisk)
	operator.POST("/machines/boot-entry", h.PostBootEntry)
	operator.POST("/machines/group", h.PostGroup)
	operator.POST("/machines/delete", h.PostDelete)
}
