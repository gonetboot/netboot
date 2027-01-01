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

package entries

import "github.com/gin-gonic/gin"

// RegisterRoutes adds the addresses.
func RegisterRoutes(viewer, operator *gin.RouterGroup, h *Handler) {
	viewer.GET("/boot-entries", h.GetEntries)
	viewer.GET("/boot-entries/:id", h.GetEntry)
	viewer.GET("/boot-entries/:id/editions", h.GetEditions)
	operator.POST("/boot-entries", h.PostEntry)
	operator.PATCH("/boot-entries/:id", h.PatchEntry)
	operator.DELETE("/boot-entries/:id", h.DeleteEntry)
	operator.POST("/boot-entries/:id/preview", h.PostPreview)
}
