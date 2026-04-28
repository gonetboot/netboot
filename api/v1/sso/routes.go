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

package sso

import "github.com/gin-gonic/gin"

// RegisterRoutes adds the addresses.
//
// The answer of a SAML provider comes as a form that a page of its own has the browser post. So
// that one address is for the pages of other sites as well, and nobody is signed in there: see
// PostSAMLCallback.
func RegisterRoutes(public, others *gin.RouterGroup, h *Handler) {
	public.GET("/sso/oidc/sign-in", h.GetOIDCSignIn)
	public.GET("/sso/oidc/callback", h.GetOIDCCallback)

	public.GET("/sso/saml/sign-in", h.GetSAMLSignIn)
	others.POST("/sso/saml/callback", h.PostSAMLCallback)
	public.GET("/sso/saml/finish", h.GetSAMLFinish)
	public.GET("/sso/saml/metadata", h.GetSAMLMetadata)
}
