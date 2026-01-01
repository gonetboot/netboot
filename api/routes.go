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

// Package api registers everything this server answers on.
//
// Routing is written at three levels, and each level knows only about the one
// below it:
//
//	api/routes.go                what exists outside a version — /health, /metrics, the fallback
//	api/v1/routes.go             which resource packages make up v1, and their tiers
//	api/v1/<resource>/routes.go  the paths of one resource
//
// Reading the top file tells you the shape of the server; reading a resource
// file tells you the shape of that resource. Neither requires holding the other
// in your head.
package api

import (
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"github.com/gonetboot/netboot/api/metrics"
	"github.com/gonetboot/netboot/api/ui"
	v1 "github.com/gonetboot/netboot/api/v1"
	"github.com/gonetboot/netboot/build"
	"github.com/gonetboot/netboot/config"
	"github.com/gonetboot/netboot/services/widgets"
)

// Deps is everything the API needs, constructed in main and passed in.
type Deps struct {
	Config  config.Config
	Log     *slog.Logger
	Metrics *metrics.Registry
	DB      *gorm.DB
	Widgets *widgets.Service
}

// RegisterAPI mounts everything that is not the fallback.
func RegisterAPI(r *gin.Engine, d Deps) {
	r.GET("/health", healthHandler(d))

	if d.Metrics != nil {
		r.GET("/metrics", metrics.RequireToken(d.Config.Server.MetricsToken), d.Metrics.Handler())
	}

	v1.RegisterRoutes(r.Group("/api/v1"), v1.Deps{
		Config:  d.Config,
		Log:     d.Log,
		DB:      d.DB,
		Widgets: d.Widgets,
	})
}

// RegisterFallback mounts the web interface, which answers every path the
// router did not match.
//
// It must be called last: it claims Gin's NoRoute handler, and anything
// registered afterwards would be unreachable for paths the router does not
// match.
func RegisterFallback(r *gin.Engine, d Deps) {
	ui.RegisterRoutes(r, d.Log)
}

// healthResponse is what /health returns.
//
// It reports the pieces separately rather than a single boolean, because the
// failure modes need different responses from whoever is looking: a database
// that is unreachable is an outage, and an interface that was not compiled in
// is a build problem.
type healthResponse struct {
	Status   string `json:"status"`
	Version  string `json:"version"`
	Database string `json:"database"`
	UI       bool   `json:"ui"`
}

func healthHandler(d Deps) gin.HandlerFunc {
	return func(c *gin.Context) {
		resp := healthResponse{
			Status:   "ok",
			Version:  d.Config.App.Version,
			Database: "ok",
			UI:       build.HasSPA(),
		}

		status := http.StatusOK
		if d.DB == nil {
			resp.Status, resp.Database, status = "degraded", "not configured", http.StatusServiceUnavailable
		} else if sqlDB, err := d.DB.DB(); err != nil {
			resp.Status, resp.Database, status = "degraded", "unavailable", http.StatusServiceUnavailable
		} else if err := sqlDB.PingContext(c.Request.Context()); err != nil {
			resp.Status, resp.Database, status = "degraded", "unreachable", http.StatusServiceUnavailable
		}

		// The probe must never be answered from a cache. An intermediary that
		// held this for even a few seconds would report a dead server as
		// healthy for exactly as long as it mattered.
		c.Header("Cache-Control", "no-store")
		c.JSON(status, resp)
	}
}
