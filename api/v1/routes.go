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

// Package v1 is the first version of the API, and who may use which part of it.
package v1

import (
	"github.com/gin-gonic/gin"

	"github.com/gonetboot/netboot/api/v1/auth"
	"github.com/gonetboot/netboot/api/v1/defaults"
	"github.com/gonetboot/netboot/api/v1/drivers"
	"github.com/gonetboot/netboot/api/v1/entries"
	"github.com/gonetboot/netboot/api/v1/events"
	"github.com/gonetboot/netboot/api/v1/formats"
	"github.com/gonetboot/netboot/api/v1/general"
	"github.com/gonetboot/netboot/api/v1/groups"
	"github.com/gonetboot/netboot/api/v1/https"
	"github.com/gonetboot/netboot/api/v1/logs"
	"github.com/gonetboot/netboot/api/v1/machines"
	"github.com/gonetboot/netboot/api/v1/media"
	"github.com/gonetboot/netboot/api/v1/networkboot"
	"github.com/gonetboot/netboot/api/v1/networks"
	"github.com/gonetboot/netboot/api/v1/overview"
	"github.com/gonetboot/netboot/api/v1/search"
	"github.com/gonetboot/netboot/api/v1/sessions"
	"github.com/gonetboot/netboot/api/v1/snippets"
	"github.com/gonetboot/netboot/api/v1/sso"
	"github.com/gonetboot/netboot/api/v1/starters"
	"github.com/gonetboot/netboot/api/v1/strangers"
	"github.com/gonetboot/netboot/api/v1/templates"
	"github.com/gonetboot/netboot/api/v1/tokens"
	"github.com/gonetboot/netboot/api/v1/users"
	"github.com/gonetboot/netboot/api/v1/ways"
	"github.com/gonetboot/netboot/middlewares"
	"github.com/gonetboot/netboot/models"
)

// RegisterRoutes adds them all.
//
// Who may do what is decided here and nowhere else, by the group a route is put in. So a new
// one has an answer to it without anybody having to think of it, and one put in the wrong
// place is mostly one that too few can use.
func RegisterRoutes(v1 *gin.RouterGroup, d Deps) {
	// Anybody. What it needs of who asks, each of these handlers sees to.
	public := v1.Group("", middlewares.OwnPages())

	// Whoever is signed in or has a token, and may still have to choose a password. It is only
	// for what that takes.
	known := v1.Group("", middlewares.Who(d.Accounts))

	// Everybody else has a password of their own.
	viewer := known.Group("", middlewares.OwnPassword())
	operator := viewer.Group("", middlewares.AtLeast(models.RoleOperator))
	admin := viewer.Group("", middlewares.AtLeast(models.RoleAdmin))

	auth.RegisterRoutes(public, known, auth.NewHandler(d.Accounts, d.Ways))
	sso.RegisterRoutes(public, v1, sso.NewHandler(d.Ways, d.Accounts))
	sessions.RegisterRoutes(viewer.Group("", middlewares.InPerson()), sessions.NewHandler(d.Accounts))
	tokens.RegisterRoutes(viewer.Group("", middlewares.InPerson()), tokens.NewHandler(d.Accounts))
	users.RegisterRoutes(admin.Group("", middlewares.InPerson()), users.NewHandler(d.Accounts))
	ways.RegisterRoutes(admin.Group("", middlewares.InPerson()), ways.NewHandler(d.Ways, d.Settings, d.Accounts))
	general.RegisterRoutes(admin, general.NewHandler(d.Settings, d.Media, d.Server))
	networkboot.RegisterRoutes(admin, networkboot.NewHandler(d.Settings, d.NetworkBoot))
	https.RegisterRoutes(admin, https.NewHandler(d.Settings, d.NetworkBoot))
	defaults.RegisterRoutes(operator, defaults.NewHandler(d.Defaults))
	logs.RegisterRoutes(admin, logs.NewHandler(d.Log))
	machines.RegisterRoutes(viewer, operator, machines.NewHandler(d.Machines, d.Installs, d.Preview))
	strangers.RegisterRoutes(viewer, operator, strangers.NewHandler(d.Strangers))
	overview.RegisterRoutes(viewer, overview.NewHandler(d.Overview, d.Networks, d.NetworkBoot, d.Settings, d.Server.Address))
	groups.RegisterRoutes(viewer, operator, groups.NewHandler(d.Groups))
	networks.RegisterRoutes(viewer, operator, networks.NewHandler(d.Networks))
	drivers.RegisterRoutes(viewer, operator, drivers.NewHandler(d.Drivers, d.Media))
	entries.RegisterRoutes(viewer, operator, entries.NewHandler(d.Entries, d.Preview, d.Editions))
	templates.RegisterRoutes(viewer, operator, templates.NewHandler(d.Templates, d.Formats, d.States, d.Plans, d.Preview))
	snippets.RegisterRoutes(viewer, operator, snippets.NewHandler(d.Templates))
	starters.RegisterRoutes(viewer, operator, starters.NewHandler(d.Templates))
	formats.RegisterRoutes(viewer, operator, formats.NewHandler(d.Formats))
	media.RegisterRoutes(viewer, operator, media.NewHandler(d.Media))
	events.RegisterRoutes(viewer, events.NewHandler(d.History))
	search.RegisterRoutes(viewer, search.NewHandler(d.Search))
}
