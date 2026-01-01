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

package widgets

import "github.com/gin-gonic/gin"

// RegisterRoutes mounts the widget endpoints.
//
// The groups arrive with their access tier already attached (see
// api/v1/routes.go). Middleware is never added to an individual route here, so
// an endpoint registered on the wrong group is stricter than intended rather
// than more permissive.
func RegisterRoutes(read, write *gin.RouterGroup, h *Handler) {
	read.GET("/widgets", h.GetWidgets)
	read.GET("/widgets/:id", h.GetWidget)

	write.POST("/widgets", h.PostWidget)
	write.PUT("/widgets/:id", h.PutWidget)
	write.DELETE("/widgets/:id", h.DeleteWidget)
}
