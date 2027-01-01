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

package middlewares_test

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/synctest"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/gonetboot/netboot/middlewares"
	"github.com/gonetboot/netboot/testsupport/check"
)

func TestASlowRequestHasALineInAnyCase(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		var out bytes.Buffer
		nobodyWants := func() bool { return false }
		router := gin.New()
		router.Use(middlewares.Begin(slog.New(slog.NewTextHandler(&out, nil))), middlewares.Log(nobodyWants))
		router.GET("/after/:time", func(c *gin.Context) {
			wait, err := time.ParseDuration(c.Param("time"))
			check.OK(t, err)
			time.Sleep(wait)
			c.Status(http.StatusOK)
		})
		get := func(ctx context.Context, path string) string {
			out.Reset()
			router.ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(ctx, http.MethodGet, path, nil))
			return out.String()
		}

		check.Equal(t, "what a quick one leaves", get(t.Context(), "/after/2s"), "")
		line := get(t.Context(), "/after/4s")
		for _, part := range []string{`level=WARN msg="slow request"`, "path=/after/4s", "browser_gave_up=false", "duration_ms=4000"} {
			check.Contains(t, line, part)
		}
		gone, leave := context.WithTimeout(t.Context(), time.Second)
		defer leave()
		check.Contains(t, get(gone, "/after/30s"), "browser_gave_up=true")
	})
}
