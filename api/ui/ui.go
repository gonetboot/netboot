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

// Package ui serves the embedded single-page application.
//
// It is registered last and claims Gin's NoRoute handler, so it can never
// shadow a real endpoint: anything the router matched has already been handled
// by the time this runs.
package ui

import (
	"io/fs"
	"log/slog"
	"net/http"
	"path"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/build"
	"github.com/gonetboot/netboot/middlewares/response"
)

// The paths that must 404 as JSON rather than fall through to the application
// shell.
//
// Without this, a typo in an API path returns 200 and a page of HTML, and the
// client reports "unexpected token < in JSON" — which sends whoever is
// debugging it looking at their parser instead of at their URL.
//
// The two lists differ in how they match, and the distinction is load-bearing.
// apiPrefixes end in "/" and own their whole subtree. apiRoots are bare names,
// and matching those by prefix would swallow any interface route that merely
// starts with the same letters — "/healthy-systems" is not "/health", and
// answering it with a JSON 404 would break a page rather than protect an
// endpoint.
var (
	apiPrefixes = []string{"/api/"}
	apiRoots    = []string{"/health", "/metrics", "/swagger"}
)

// RegisterRoutes mounts the interface. Call it last.
func RegisterRoutes(r *gin.Engine, log *slog.Logger) {
	sub, err := build.SPA()
	if err != nil || !build.HasSPA() {
		log.Warn("web interface not compiled in; serving the API only",
			"hint", "run `make build`, which builds the SPA before the binary")
		r.NoRoute(jsonNotFound)
		return
	}

	// Both are conventionally fetched from the root by browsers and crawlers
	// regardless of what the application does, so they get real routes rather
	// than relying on the fallback.
	r.GET("/favicon.ico", func(c *gin.Context) { serveFile(c, sub, "favicon.ico") })
	r.GET("/robots.txt", func(c *gin.Context) { serveFile(c, sub, "robots.txt") })

	r.NoRoute(func(c *gin.Context) {
		if isAPIPath(c.Request.URL.Path) {
			jsonNotFound(c)
			return
		}
		serveSPA(c, sub)
	})
}

func isAPIPath(p string) bool {
	for _, prefix := range apiPrefixes {
		if strings.HasPrefix(p, prefix) {
			return true
		}
	}
	for _, root := range apiRoots {
		if p == root || strings.HasPrefix(p, root+"/") {
			return true
		}
	}
	return false
}

func jsonNotFound(c *gin.Context) {
	response.Fail(c, apierr.NotFound("no such endpoint"))
}

// serveSPA serves a real file when one exists at the path, and the application
// shell otherwise.
//
// The fallback is what makes client-side routing work: a browser asked to open
// /systems/42 directly requests that path from the server, which has no such
// file, and must answer with index.html so the router can take over.
func serveSPA(c *gin.Context, sub fs.FS) {
	name := strings.TrimPrefix(path.Clean("/"+c.Request.URL.Path), "/")
	if name == "" {
		name = "index.html"
	}

	// path.Clean has already resolved any "..", so a traversal cannot survive
	// it. This is the belt to that braces: fs.FS rejects such names anyway, and
	// being explicit costs one comparison on a path that serves static assets.
	if name == ".." || strings.HasPrefix(name, "../") {
		jsonNotFound(c)
		return
	}

	if info, err := fs.Stat(sub, name); err == nil && !info.IsDir() {
		serveFile(c, sub, name)
		return
	}
	serveFile(c, sub, "index.html")
}

func serveFile(c *gin.Context, sub fs.FS, name string) {
	data, err := fs.ReadFile(sub, name)
	if err != nil {
		jsonNotFound(c)
		return
	}

	// Vite content-hashes everything under assets/, so those names change
	// whenever their contents do and can be cached forever. The shell must not
	// be cached at all: it is the file that names the current asset bundle, and
	// a stale copy points a browser at a bundle that no longer exists.
	if strings.HasPrefix(name, "assets/") {
		c.Header("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		c.Header("Cache-Control", "no-store")
	}

	c.Data(http.StatusOK, contentType(name), data)
}

// contentType maps an extension to a MIME type explicitly.
//
// http.DetectContentType is not usable here: it sniffs content, and for
// JavaScript and CSS it returns text/plain. With X-Content-Type-Options set to
// nosniff — which the security headers do set — a browser refuses to execute or
// apply either, and the page loads blank with no error anyone can act on.
func contentType(name string) string {
	switch strings.ToLower(path.Ext(name)) {
	case ".html":
		return "text/html; charset=utf-8"
	case ".js", ".mjs":
		return "text/javascript; charset=utf-8"
	case ".css":
		return "text/css; charset=utf-8"
	case ".json":
		return "application/json; charset=utf-8"
	case ".svg":
		return "image/svg+xml"
	case ".png":
		return "image/png"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".webp":
		return "image/webp"
	case ".gif":
		return "image/gif"
	case ".ico":
		return "image/x-icon"
	case ".woff2":
		return "font/woff2"
	case ".woff":
		return "font/woff"
	case ".map":
		return "application/json; charset=utf-8"
	case ".txt":
		return "text/plain; charset=utf-8"
	default:
		return "application/octet-stream"
	}
}
