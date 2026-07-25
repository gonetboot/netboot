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

package middlewares

import (
	"math"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/gonetboot/netboot/services/accounts"
)

// sessionCookie holds what a browser shows for its session. The page cannot read it, so
// nothing that gets into the page can take it away.
const sessionCookie = "netboot_session"

// SetSession gives a browser its session. Unless it is to be remembered, the browser forgets
// it when it is closed.
func SetSession(c *gin.Context, signed *accounts.Signed) {
	cookie := newCookie(c, signed.Credential)
	if signed.Session.Remembered {
		cookie.MaxAge = int(math.Ceil(time.Until(signed.Session.ExpiresAt).Seconds()))
	}
	http.SetCookie(c.Writer, cookie)
}

// ClearSession has a browser forget its session.
func ClearSession(c *gin.Context) {
	cookie := newCookie(c, "")
	cookie.MaxAge = -1
	http.SetCookie(c.Writer, cookie)
}

func newCookie(c *gin.Context, value string) *http.Cookie {
	// One that is Secure would never come back to a server that is reached over plain HTTP.
	return &http.Cookie{
		Name: sessionCookie, Value: value, Path: "/",
		HttpOnly: true, Secure: secure(c), SameSite: http.SameSiteStrictMode,
	}
}

// secure reports whether whoever asks came over HTTPS, to this server or to the proxy in
// front of it.
func secure(c *gin.Context) bool {
	return c.Request.TLS != nil || (ViaProxy(c) && nearest(c, "X-Forwarded-Proto") == "https")
}

// foreign reports whether a request that changes something was made by the page of another
// site. A browser keeps the cookie from such a one by itself. This is for one that does not,
// and for what is asked before there is a cookie, so that nobody can be signed in to an
// account that somebody else chose.
//
// A browser says where a request is from, and what says nothing is not a browser. Over plain
// HTTP it says only the address of the page, which has to be the one it reached this server at.
func foreign(c *gin.Context) bool {
	switch c.Request.Method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return false
	}
	if site := c.GetHeader("Sec-Fetch-Site"); site != "" {
		return site != "same-origin"
	}
	origin := c.GetHeader("Origin")
	return origin != "" && !strings.EqualFold(origin, Address(c))
}
