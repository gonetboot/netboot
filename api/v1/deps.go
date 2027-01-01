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

package v1

import (
	"github.com/gonetboot/netboot/api/v1/general"
	"github.com/gonetboot/netboot/api/v1/preview"
	"github.com/gonetboot/netboot/services/accounts"
	"github.com/gonetboot/netboot/services/boot"
	"github.com/gonetboot/netboot/services/defaults"
	"github.com/gonetboot/netboot/services/drivers"
	"github.com/gonetboot/netboot/services/entries"
	"github.com/gonetboot/netboot/services/formats"
	"github.com/gonetboot/netboot/services/groups"
	"github.com/gonetboot/netboot/services/history"
	"github.com/gonetboot/netboot/services/installs"
	"github.com/gonetboot/netboot/services/logbook"
	"github.com/gonetboot/netboot/services/machines"
	"github.com/gonetboot/netboot/services/media"
	"github.com/gonetboot/netboot/services/networkboot"
	"github.com/gonetboot/netboot/services/networks"
	"github.com/gonetboot/netboot/services/overview"
	"github.com/gonetboot/netboot/services/plan"
	"github.com/gonetboot/netboot/services/search"
	"github.com/gonetboot/netboot/services/settings"
	"github.com/gonetboot/netboot/services/states"
	"github.com/gonetboot/netboot/services/strangers"
	"github.com/gonetboot/netboot/services/templates"
	"github.com/gonetboot/netboot/services/ways"
)

// Deps is what the handlers need. It has a file of its own because a service is mostly called
// what its handlers are, and routes.go is about those.
type Deps struct {
	Accounts    *accounts.Service
	Defaults    *defaults.Service
	Drivers     *drivers.Store
	Editions    boot.Editions
	Entries     *entries.Service
	Formats     *formats.Service
	Groups      *groups.Service
	History     *history.Service
	Installs    *installs.Service
	Machines    *machines.Service
	Media       *media.Service
	Networks    *networks.Service
	Overview    *overview.Service
	Plans       *plan.Service
	Preview     *preview.Preview
	Search      *search.Service
	States      *states.Service
	Strangers   *strangers.Service
	Templates   *templates.Service
	Settings    *settings.Service
	NetworkBoot *networkboot.Service
	Log         *logbook.Book
	Ways        *ways.Service
	Server      general.Server
}
