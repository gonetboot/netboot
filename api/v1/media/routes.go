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

package media

import "github.com/gin-gonic/gin"

// RegisterRoutes adds the addresses.
func RegisterRoutes(viewer, operator *gin.RouterGroup, h *Handler) {
	viewer.GET("/media", h.GetSystems)
	operator.POST("/media", h.PostSystem)
	viewer.GET("/media/store", h.GetStore)
	operator.POST("/media/store", h.PostStore)
	viewer.GET("/media/images", h.GetImages)
	viewer.GET("/media/bootloaders", h.GetBootloaders)
	operator.POST("/media/bootloaders", h.PostBootloaders)
	viewer.GET("/media/:id", h.GetSystem)
	operator.DELETE("/media/:id", h.DeleteSystem)
	operator.PUT("/media/:id/image", h.PutImage)
	operator.POST("/media/:id/again", h.PostAgain)
	operator.POST("/media/:id/cancel", h.PostCancel)
}
