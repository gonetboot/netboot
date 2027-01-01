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

package ways

import "github.com/gin-gonic/gin"

// RegisterRoutes adds the addresses.
func RegisterRoutes(keeper *gin.RouterGroup, h *Handler) {
	keeper.GET("/settings/sign-in", h.GetWays)
	keeper.POST("/settings/sign-in", h.PostWays)
	keeper.GET("/settings/sign-in/:way", h.GetWay)
	keeper.PATCH("/settings/sign-in/:way", h.PatchWay)
	keeper.POST("/settings/sign-in/:way/try", h.PostTry)
	keeper.POST("/settings/sign-in/saml/key", h.PostKey)
	keeper.GET("/settings/sign-in/saml/metadata", h.GetMetadata)
}
