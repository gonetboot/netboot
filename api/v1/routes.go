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

// Package v1 is the first version of the JSON API.
//
// This file does one thing: it says which resource packages make up v1 and
// which access tier each of them sits behind. It knows nothing about individual
// paths — those live in each resource's own routes.go — and the composition
// root knows nothing about either.
package v1

import (
	"log/slog"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	widgetsapi "github.com/gonetboot/netboot/api/v1/widgets"
	"github.com/gonetboot/netboot/config"
	"github.com/gonetboot/netboot/services/widgets"
)

// Deps is everything the version needs, constructed in main and passed down.
//
// One struct rather than a parameter list, so adding a service does not change
// the signature of every level of route registration.
type Deps struct {
	Config  config.Config
	Log     *slog.Logger
	DB      *gorm.DB
	Widgets *widgets.Service
}

// RegisterRoutes mounts every v1 resource on g.
//
// The tiers are the security model of the whole API, and they are expressed
// once, here. The skeleton has no authentication yet, so both tiers are open;
// when auth lands, `read` gains RequireAuth and `write` gains a role check, and
// every endpoint inherits the change by where it is registered:
//
//	public  no credential at all
//	read    authenticated — the default tier
//	write   read, plus a role that may change things
//
// Middleware goes on the group, never on the individual route. A new endpoint
// therefore inherits a tier by where it is registered, and getting that wrong
// makes it stricter rather than more permissive.
func RegisterRoutes(g *gin.RouterGroup, d Deps) {
	read := g.Group("")
	write := read.Group("")

	// One line per resource package, on the tiers it needs.
	widgetsapi.RegisterRoutes(read, write, widgetsapi.NewHandler(d.Widgets))
}
