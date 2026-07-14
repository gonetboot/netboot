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

// Package middlewares is what every request goes through on its way to a handler. The order
// they come in matters, and is set in one place: see app.newEngine.
package middlewares

import (
	"crypto/rand"
	"log/slog"
	"net/http"
	"regexp"
	"runtime/debug"
	"slices"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/middlewares/response"
)

// requestIDHeader is where a request's number is read from and sent back in.
const requestIDHeader = "X-Request-ID"

// How much of its method and its path is in the log, in bytes. No method that there is has more
// letters, and hardly any file that a machine fetches.
const (
	longestMethod = 20
	longestPath   = 500
)

// Begin gives every request a number and a logger that puts it on each line.
//
// A number the request came with is kept, so that what was begun at a proxy can be followed
// here. It is only ever written down, and never looked anything up by.
func Begin(log *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		id := c.GetHeader(requestIDHeader)
		if !plainWord(id) {
			id = rand.Text()
		}
		c.Header(requestIDHeader, id)
		response.Begin(c, id, log.With(
			"method", response.Cut(c.Request.Method, longestMethod),
			"path", response.Cut(machines.ReplaceAllString(c.Request.URL.Path, "$1…"), longestPath),
		))
		c.Next()
	}
}

// machines is the part of an address that has the token of a machine in it. Whoever has that
// is given its answer file, so it is not for the log.
var machines = regexp.MustCompile(`^(/(?:autoinstall|install)/)[^/]+`)

func plainWord(s string) bool {
	if s == "" || len(s) > 128 {
		return false
	}
	return !slices.ContainsFunc([]byte(s), func(b byte) bool { return b <= ' ' || b > '~' })
}

// LineOfRequest is the message of the line that every request gets.
const LineOfRequest = "request"

// Log writes a line for every request, at the level of how it went. What is asked over and
// over while a page is open is left out unless it failed, or it would be most of the log. That
// is named by its route, as in /things/:id.
func Log(quiet ...string) gin.HandlerFunc {
	return func(c *gin.Context) {
		began := time.Now()
		c.Next()

		status := c.Writer.Status()
		level := slog.LevelInfo
		switch {
		case status >= http.StatusInternalServerError:
			level = slog.LevelError
		case status >= http.StatusBadRequest:
			level = slog.LevelWarn
		case slices.Contains(quiet, c.FullPath()):
			return
		}
		log := response.Logger(c).With(
			"status", status,
			"duration_ms", time.Since(began).Milliseconds(),
			"bytes", max(c.Writer.Size(), 0),
			"client", c.ClientIP(),
		)
		if ViaProxy(c) {
			log = log.With("proxy", Peer(c))
		}
		log.Log(c.Request.Context(), level, LineOfRequest)
	}
}

// Recover answers a request whose handler panicked, and logs where it did.
func Recover() gin.HandlerFunc {
	return gin.CustomRecoveryWithWriter(nil, func(c *gin.Context, reason any) {
		response.Logger(c).Error("a handler panicked", "reason", reason, "stack", string(debug.Stack()))
		response.Fail(c, apierr.Internal())
	})
}

// Secure sets the headers that say what a browser may do with what comes from here. policy is
// where the page may load from: see ui.Policy.
//
// Nothing is kept anywhere, in a browser or on the way to it: there are passwords in some of
// it, and what a machine is to boot can be something else a minute later. What may be kept
// says so itself.
func Secure(policy string) gin.HandlerFunc {
	return func(c *gin.Context) {
		h := c.Writer.Header()
		h.Set("Cache-Control", "no-store")
		h.Set("Content-Security-Policy", policy)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		h.Set("Cross-Origin-Opener-Policy", "same-origin")
		c.Next()
	}
}
