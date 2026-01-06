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

package auth

import (
	"github.com/gin-gonic/gin"

	"github.com/gonetboot/netboot/middlewares"
)

// RegisterRoutes adds the addresses.
func RegisterRoutes(public, known *gin.RouterGroup, h *Handler) {
	public.GET("/auth/setup", h.GetSetup)
	public.POST("/auth/setup", h.PostSetup)
	public.POST("/auth/sign-in", h.PostSignIn)

	known.GET("/auth/me", h.GetMe)
	known.POST("/auth/sign-out", h.PostSignOut)
	known.POST("/auth/password", middlewares.InPerson(), h.PostPassword)
}
