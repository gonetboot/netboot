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
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

// SetPassing gives a browser something to bring back in a while, and only to one part of this
// server. No page can read it.
//
// A browser brings it along when another site sends somebody here, which is how they come back
// from their provider. It does not when another site has it post something.
func SetPassing(c *gin.Context, name, value, path string, lasts time.Duration) {
	http.SetCookie(c.Writer, &http.Cookie{
		Name: name, Value: value, Path: path, MaxAge: int(lasts.Seconds()),
		HttpOnly: true, Secure: secure(c), SameSite: http.SameSiteLaxMode,
	})
}

// Passing is what a browser was given to bring back, or nothing. It can be anything: whoever
// asks for it has to see whether it is theirs.
func Passing(c *gin.Context, name string) string {
	// Gin would read a plus sign in it as a space.
	cookie, err := c.Request.Cookie(name)
	if err != nil {
		return ""
	}
	return cookie.Value
}

// ClearPassing has a browser forget it.
func ClearPassing(c *gin.Context, name, path string) {
	SetPassing(c, name, "", path, -time.Second)
}

// Why somebody was not signed in at their provider, they are told by the sign-in page. It asks
// this server who is there anyway, and that is the only request that has this along.
const (
	refusalCookie = "netboot_refused"
	refusalPath   = "/api/v1/auth"
)

// SetRefusal gives a browser the reason to bring back, as services/ways has sealed it.
func SetRefusal(c *gin.Context, sealed string) {
	SetPassing(c, refusalCookie, sealed, refusalPath, time.Minute)
}

// TakeRefusal is that reason, which is told once.
func TakeRefusal(c *gin.Context) (sealed string) {
	if sealed = Passing(c, refusalCookie); sealed != "" {
		ClearPassing(c, refusalCookie, refusalPath)
	}
	return sealed
}
