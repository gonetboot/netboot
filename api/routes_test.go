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

package api_test

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/gonetboot/netboot/api"
	"github.com/gonetboot/netboot/config"
	"github.com/gonetboot/netboot/migrations"
	"github.com/gonetboot/netboot/services/widgets"
	"github.com/gonetboot/netboot/testsupport"
)

func newRouter(t *testing.T) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)

	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	d := api.Deps{
		Config: config.Load(),
		Log:    log,
	}
	gdb := testsupport.OpenDB(t)
	if err := migrations.Run(gdb); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	d.DB = gdb
	d.Widgets = widgets.New(gdb, log)

	r := gin.New()
	api.RegisterAPI(r, d)
	api.RegisterFallback(r, d)
	return r
}

// TestRouteTable asserts the complete set of routes. A new endpoint needs a
// line here, which is the point: adding a route is a decision someone should
// see in review, including which tier it was registered on.
func TestRouteTable(t *testing.T) {
	want := []string{
		"DELETE /api/v1/widgets/:id",
		"GET /api/v1/widgets",
		"GET /api/v1/widgets/:id",
		"GET /health",
		"POST /api/v1/widgets",
		"PUT /api/v1/widgets/:id",
	}

	var got []string
	for _, r := range newRouter(t).Routes() {
		// UI routes depend on whether the SPA was built; they are covered by
		// the ui package's own tests.
		if r.Path == "/favicon.ico" || r.Path == "/robots.txt" {
			continue
		}
		got = append(got, r.Method+" "+r.Path)
	}
	sort.Strings(got)

	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("route table changed:\n got: %v\nwant: %v", got, want)
	}
}

func TestHealth(t *testing.T) {
	rec := do(newRouter(t), http.MethodGet, "/health", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"status":"ok"`) {
		t.Fatalf("health = %d %s", rec.Code, rec.Body)
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("/health must never be cached")
	}
}

func TestUnknownAPIPathIsAJSON404(t *testing.T) {
	rec := do(newRouter(t), http.MethodGet, "/api/v1/nope", "")
	if rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), `"code":"not_found"`) {
		t.Fatalf("unknown API path must 404 as JSON, got %d %s", rec.Code, rec.Body)
	}
}

func TestWidgetLifecycle(t *testing.T) {
	r := newRouter(t)

	rec := do(r, http.MethodPost, "/api/v1/widgets", `{"name":"first"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create = %d %s", rec.Code, rec.Body)
	}

	rec = do(r, http.MethodPost, "/api/v1/widgets", `{"name":"first"}`)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), `"code":"conflict"`) {
		t.Fatalf("duplicate = %d %s", rec.Code, rec.Body)
	}

	rec = do(r, http.MethodGet, "/api/v1/widgets", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"total":1`) {
		t.Fatalf("list = %d %s", rec.Code, rec.Body)
	}

	rec = do(r, http.MethodGet, "/api/v1/widgets/abc", "")
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("bad id = %d %s", rec.Code, rec.Body)
	}
}

func do(r http.Handler, method, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequestWithContext(context.Background(), method, path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec
}
