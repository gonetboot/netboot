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

// Package api is every address this server answers at.
//
// It is written in three levels, each of which knows only the next: here is what is outside a
// version, api/v1/routes.go has what is in it and who may use it, and each resource there has
// the addresses of its own.
package api

import (
	"net/http"
	"net/netip"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"github.com/gonetboot/netboot/api/boot"
	"github.com/gonetboot/netboot/api/files"
	"github.com/gonetboot/netboot/api/metrics"
	"github.com/gonetboot/netboot/api/ui"
	v1 "github.com/gonetboot/netboot/api/v1"
	"github.com/gonetboot/netboot/apierr"
	"github.com/gonetboot/netboot/middlewares"
	"github.com/gonetboot/netboot/middlewares/response"
)

// Deps is what the handlers need.
type Deps struct {
	Version string
	DB      *gorm.DB
	Metrics *metrics.Metrics
	UI      *ui.UI
	Boot    *boot.Handler
	// HTTPSAt is where a browser that wants a page at some host is sent for it, if anywhere.
	HTTPSAt func(host string) string

	V1 v1.Deps
}

// RegisterRoutes adds them all.
func RegisterRoutes(r *gin.Engine, d Deps) {
	r.GET("/health", getHealth(d.Version, d.DB, d.UI.Built()))
	r.GET("/metrics", d.Metrics.Serve(d.V1.Settings.MayReadMetrics))

	forMachines(r, d)
	v1.RegisterRoutes(r.Group("/api/v1"), d.V1)

	// Every address that is not above, which are the interface's. Its page about what machines
	// fetch would otherwise be taken for the folder of that.
	pages := []gin.HandlerFunc{overHTTPS(d), d.UI.Handle}
	r.GET("/media", pages...)
	r.HEAD("/media", pages...)
	r.NoRoute(pages...)
}

// overHTTPS sends a browser that wants a page over plain HTTP to where it is encrypted, when
// somebody has said so. Only pages are: neither machines nor scripts would go there. No browser is
// to remember it, so that nobody is kept out by a certificate that is wrong one day.
func overHTTPS(d Deps) gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.Request.TLS != nil || middlewares.ViaProxy(c) || !d.UI.Pages(c.Request) {
			return
		}
		if at := d.HTTPSAt(c.Request.Host); at != "" {
			sendOn(c, at)
		}
	}
}

// sendOn has a browser get the same page at another address. It asks here again the next time, as
// that can be somewhere else by then.
func sendOn(c *gin.Context, at string) {
	c.Header("Cache-Control", "no-store")
	c.Redirect(http.StatusTemporaryRedirect, at+c.Request.URL.RequestURI())
	c.Abort()
}

// RegisterForMachines adds only what machines ask for, for a port that they have for themselves.
// Somebody who opens that in a browser can be sent to where the pages are. Only a browser is, as
// what a machine lacks is to be missing there, and nobody who comes through a proxy, because that
// would go round in circles.
func RegisterForMachines(r *gin.Engine, d Deps) {
	forMachines(r, d)
	r.NoRoute(func(c *gin.Context) {
		at := d.V1.Settings.Now().PagesURL
		if at != "" && at != "http://"+c.Request.Host && !middlewares.ViaProxy(c) && strings.Contains(c.GetHeader("Accept"), "text/html") && d.UI.Pages(c.Request) {
			sendOn(c, at)
			return
		}
		response.Fail(c, apierr.NotFound("There is only what machines fetch at this port, and none of the pages of Netboot."))
	})
}

// forMachines is what machines ask for. None of them can sign in, so it goes by where they are.
func forMachines(r *gin.Engine, d Deps) {
	machines := r.Group("", middlewares.ForMachines(), middlewares.MayBoot(func(from netip.Addr) bool { return d.V1.Settings.Now().MayBoot(from) }))
	boot.RegisterRoutes(machines, d.Boot)
	files.RegisterRoutes(machines, files.NewHandler(d.V1.Media.Store))
}
