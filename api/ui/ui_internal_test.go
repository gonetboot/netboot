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

package ui

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"

	"github.com/gin-gonic/gin"

	"github.com/gonetboot/netboot/build"
)

func init() { gin.SetMode(gin.TestMode) }

// fakeSPA stands in for the embedded build. Using fstest.MapFS rather than the
// real embed is what lets these run without the frontend having been built.
func fakeSPA() fstest.MapFS {
	return fstest.MapFS{
		"index.html":            {Data: []byte("<!doctype html><div id=app></div>")},
		"favicon.ico":           {Data: []byte("icon")},
		"robots.txt":            {Data: []byte("User-agent: *")},
		"assets/js/abc123.js":   {Data: []byte("console.log(1)")},
		"assets/css/abc123.css": {Data: []byte("body{}")},
		"assets/fonts/x.woff2":  {Data: []byte("font")},
	}
}

func serve(t *testing.T, path string) *httptest.ResponseRecorder {
	t.Helper()
	sub := fakeSPA()
	w := httptest.NewRecorder()
	r := gin.New()
	r.NoRoute(func(c *gin.Context) {
		if isAPIPath(c.Request.URL.Path) {
			jsonNotFound(c)
			return
		}
		serveSPA(c, sub)
	})
	r.ServeHTTP(w, httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil))
	return w
}

// A browser asked to open /widgets/42 directly requests that path from the
// server, which has no such file. Answering with the shell is what makes
// client-side routing work at all.
func TestDeepLinkFallsBackToShell(t *testing.T) {
	for _, path := range []string{"/", "/widgets", "/widgets/42", "/settings/1"} {
		t.Run(path, func(t *testing.T) {
			w := serve(t, path)
			if w.Code != http.StatusOK {
				t.Fatalf("GET %s = %d, want 200", path, w.Code)
			}
			if got := w.Header().Get("Content-Type"); got != "text/html; charset=utf-8" {
				t.Errorf("Content-Type = %q, want HTML", got)
			}
			if w.Body.String() == "" {
				t.Error("empty body")
			}
		})
	}
}

func TestRealFilesAreServed(t *testing.T) {
	w := serve(t, "/assets/js/abc123.js")
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d", w.Code)
	}
	if got := w.Body.String(); got != "console.log(1)" {
		t.Fatalf("body = %q, want the asset itself rather than the shell", got)
	}
}

// http.DetectContentType returns text/plain for JavaScript and CSS. With
// nosniff set — which the security headers do set — a browser refuses to
// execute or apply either, and the page loads blank with no error anyone can
// act on. So the mapping is explicit and this is what checks it.
func TestContentTypes(t *testing.T) {
	tests := map[string]string{
		"index.html":            "text/html; charset=utf-8",
		"assets/js/abc123.js":   "text/javascript; charset=utf-8",
		"assets/css/abc123.css": "text/css; charset=utf-8",
		"assets/fonts/x.woff2":  "font/woff2",
		"favicon.ico":           "image/x-icon",
		"robots.txt":            "text/plain; charset=utf-8",
		"a.svg":                 "image/svg+xml",
		"a.png":                 "image/png",
		"a.jpg":                 "image/jpeg",
		"a.json":                "application/json; charset=utf-8",
		"a.unknown":             "application/octet-stream",
	}
	for name, want := range tests {
		if got := contentType(name); got != want {
			t.Errorf("contentType(%q) = %q, want %q", name, got, want)
		}
	}
}

// Hashed assets can be cached forever; the shell must not be cached at all,
// because it is the file that names the current bundle and a stale copy points
// a browser at one that no longer exists.
func TestCaching(t *testing.T) {
	if got := serve(t, "/assets/js/abc123.js").Header().Get("Cache-Control"); got != "public, max-age=31536000, immutable" {
		t.Errorf("asset Cache-Control = %q", got)
	}
	if got := serve(t, "/").Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("shell Cache-Control = %q, want no-store", got)
	}
}

func TestAPIPathsDoNotFallThrough(t *testing.T) {
	for _, path := range []string{"/api/v1/systems", "/api/v2/x", "/health", "/metrics", "/swagger"} {
		t.Run(path, func(t *testing.T) {
			w := serve(t, path)
			if w.Code != http.StatusNotFound {
				t.Fatalf("GET %s = %d, want 404", path, w.Code)
			}
			if got := w.Header().Get("Content-Type"); got != "application/json; charset=utf-8" {
				t.Fatalf("Content-Type = %q, want JSON — an HTML body here makes the client report a parse error", got)
			}
		})
	}
}

func TestTraversalIsRefused(t *testing.T) {
	// path.Clean resolves these before the lookup, so they land on the shell
	// rather than escaping the FS. What must never happen is a file from
	// outside the embedded tree being served.
	for _, path := range []string{"/../main.go", "/../../etc/passwd", "/assets/../../../etc/passwd"} {
		t.Run(path, func(t *testing.T) {
			w := serve(t, path)
			body := w.Body.String()
			if body != "<!doctype html><div id=app></div>" && w.Code != http.StatusNotFound {
				t.Fatalf("GET %s served %d: %q", path, w.Code, body)
			}
		})
	}
}

func TestIsAPIPath(t *testing.T) {
	yes := []string{"/api/", "/api/v1/x", "/health", "/metrics", "/swagger/index.html"}
	no := []string{"/", "/systems", "/apiary", "/healthy-systems", "/metricsish"}

	for _, p := range yes {
		if !isAPIPath(p) {
			t.Errorf("isAPIPath(%q) = false, want true", p)
		}
	}
	for _, p := range no {
		if isAPIPath(p) {
			t.Errorf("isAPIPath(%q) = true, want false", p)
		}
	}
}

// Registration when nothing was built. The API must still work — running
// without a UI is a supported state, not a failure — and every path must answer
// as JSON rather than 500 on a nil filesystem.
func TestRegisterRoutesWithoutAnEmbeddedSPA(t *testing.T) {
	if hasEmbeddedSPA() {
		t.Skip("this build has an embedded SPA; the no-UI path cannot be exercised")
	}

	r := gin.New()
	RegisterRoutes(r, slog.New(slog.NewTextHandler(io.Discard, nil)))

	for _, path := range []string{"/", "/systems/42", "/api/v1/systems"} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil))

		if w.Code != http.StatusNotFound {
			t.Errorf("GET %s = %d, want 404", path, w.Code)
		}
		if got := w.Header().Get("Content-Type"); got != "application/json; charset=utf-8" {
			t.Errorf("GET %s Content-Type = %q, want JSON", path, got)
		}
	}
}

func hasEmbeddedSPA() bool { return build.HasSPA() }
