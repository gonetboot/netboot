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
	"cmp"
	"maps"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/gonetboot/netboot/app/apptest"
	"github.com/gonetboot/netboot/config"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/testsupport/check"
)

// Who may use an address: the least role it takes, and whether a script can. Machines have no
// role, and what they ask for is only for where the settings let them boot.
type access struct {
	role     models.Role
	inPerson bool
	boots    bool
}

var (
	anybody  = access{}
	machines = access{boots: true}
	known    = access{role: models.RoleViewer}
	own      = access{role: models.RoleViewer, inPerson: true}
	operator = access{role: models.RoleOperator}
	admin    = access{role: models.RoleAdmin}
	keeper   = access{role: models.RoleAdmin, inPerson: true}
)

// addresses is every address there is, and who may use it. A new one is refused by this test
// until somebody has written down here who it is for.
var addresses = map[string]access{
	"GET /health":  anybody,
	"GET /metrics": anybody,

	"GET /boot.ipxe":                                machines,
	"GET /autoinstall/:token":                       machines,
	"GET /autoinstall/:token/user-data":             machines,
	"GET /autoinstall/:token/meta-data":             machines,
	"GET /autoinstall/:token/network-config":        machines,
	"GET /autoinstall/:token/vendor-data":           machines,
	"GET /autoinstall/:token/netboot.apkovl.tar.gz": machines,
	"GET /autoinstall/:token/winpeshl.ini":          machines,
	"GET /autoinstall/:token/install.cmd":           machines,
	"GET /autoinstall/:token/netboot-fetch.exe":     machines,
	"GET /install/:token/done":                      machines,
	"POST /install/:token/done":                     machines,
	"GET /install/:token/failed":                    machines,
	"POST /install/:token/failed":                   machines,

	"GET /media":       anybody, // the page about them
	"GET /media/*path": machines,

	"GET /api/v1/auth":           anybody,
	"POST /api/v1/auth/setup":    anybody,
	"POST /api/v1/auth/sign-in":  anybody,
	"GET /api/v1/auth/me":        known,
	"POST /api/v1/auth/sign-out": known,
	"POST /api/v1/auth/password": own,

	"GET /api/v1/sso/oidc/sign-in":   anybody,
	"GET /api/v1/sso/oidc/callback":  anybody,
	"GET /api/v1/sso/saml/sign-in":   anybody,
	"POST /api/v1/sso/saml/callback": anybody,
	"GET /api/v1/sso/saml/finish":    anybody,
	"GET /api/v1/sso/saml/metadata":  anybody,

	"GET /api/v1/sessions":        own,
	"DELETE /api/v1/sessions":     own,
	"DELETE /api/v1/sessions/:id": own,

	"GET /api/v1/tokens":        own,
	"POST /api/v1/tokens":       own,
	"DELETE /api/v1/tokens/:id": own,

	"GET /api/v1/users":               keeper,
	"POST /api/v1/users":              keeper,
	"GET /api/v1/users/:id":           keeper,
	"PATCH /api/v1/users/:id":         keeper,
	"DELETE /api/v1/users/:id":        keeper,
	"POST /api/v1/users/:id/password": keeper,

	"GET /api/v1/boot-entries":              known,
	"POST /api/v1/boot-entries":             operator,
	"GET /api/v1/boot-entries/:id":          known,
	"PATCH /api/v1/boot-entries/:id":        operator,
	"DELETE /api/v1/boot-entries/:id":       operator,
	"POST /api/v1/boot-entries/:id/preview": operator,
	"GET /api/v1/boot-entries/:id/editions": known,

	"GET /api/v1/machines":                 known,
	"POST /api/v1/machines":                operator,
	"POST /api/v1/machines/several":        operator,
	"GET /api/v1/machines/:id":             known,
	"PATCH /api/v1/machines/:id":           operator,
	"DELETE /api/v1/machines/:id":          operator,
	"GET /api/v1/machines/:id/preview":     operator,
	"POST /api/v1/machines/:id/did-finish": operator,
	"POST /api/v1/machines/install":        operator,
	"POST /api/v1/machines/start":          operator,
	"POST /api/v1/machines/own-disk":       operator,
	"POST /api/v1/machines/boot-entry":     operator,
	"POST /api/v1/machines/group":          operator,
	"POST /api/v1/machines/delete":         operator,

	"GET /api/v1/strangers":         known,
	"DELETE /api/v1/strangers/:mac": operator,

	"GET /api/v1/search":   known,
	"GET /api/v1/overview": known,
	"GET /api/v1/status":   known,

	"GET /api/v1/groups":               known,
	"POST /api/v1/groups":              operator,
	"GET /api/v1/groups/:id":           known,
	"PATCH /api/v1/groups/:id":         operator,
	"DELETE /api/v1/groups/:id":        operator,
	"POST /api/v1/groups/:id/install":  operator,
	"POST /api/v1/groups/:id/start":    operator,
	"POST /api/v1/groups/:id/own-disk": operator,

	"GET /api/v1/templates":              known,
	"POST /api/v1/templates":             operator,
	"GET /api/v1/templates/:id":          known,
	"PATCH /api/v1/templates/:id":        operator,
	"DELETE /api/v1/templates/:id":       operator,
	"POST /api/v1/templates/:id/preview": operator,

	"GET /api/v1/snippets":        known,
	"POST /api/v1/snippets":       operator,
	"GET /api/v1/snippets/:id":    known,
	"PATCH /api/v1/snippets/:id":  operator,
	"DELETE /api/v1/snippets/:id": operator,

	"GET /api/v1/starters":       known,
	"POST /api/v1/starters":      operator,
	"GET /api/v1/starters/:name": known,

	"GET /api/v1/formats/:format":        known,
	"POST /api/v1/formats/:format/read":  known,
	"POST /api/v1/formats/:format/place": operator,

	"GET /api/v1/media":              known,
	"POST /api/v1/media":             operator,
	"GET /api/v1/media/store":        known,
	"GET /api/v1/media/images":       known,
	"GET /api/v1/media/bootloaders":  known,
	"POST /api/v1/media/bootloaders": operator,
	"GET /api/v1/media/:id":          known,
	"DELETE /api/v1/media/:id":       operator,
	"PUT /api/v1/media/:id/image":    operator,
	"POST /api/v1/media/:id/again":   operator,
	"POST /api/v1/media/:id/cancel":  operator,

	"GET /api/v1/events":        known,
	"GET /api/v1/installs/days": known,

	"GET /api/v1/settings/general":          admin,
	"PATCH /api/v1/settings/general":        admin,
	"GET /api/v1/settings/install":          operator,
	"PATCH /api/v1/settings/install":        operator,
	"POST /api/v1/settings/metrics-token":   admin,
	"DELETE /api/v1/settings/metrics-token": admin,
	"GET /api/v1/settings/network-boot":     admin,
	"PATCH /api/v1/settings/network-boot":   admin,
	"POST /api/v1/settings/network-boot":    admin,
	"GET /api/v1/logs":                      admin,

	"GET /api/v1/settings/sign-in":               keeper,
	"POST /api/v1/settings/sign-in":              keeper,
	"GET /api/v1/settings/sign-in/:way":          keeper,
	"PATCH /api/v1/settings/sign-in/:way":        keeper,
	"POST /api/v1/settings/sign-in/:way/try":     keeper,
	"POST /api/v1/settings/sign-in/saml/key":     keeper,
	"GET /api/v1/settings/sign-in/saml/metadata": keeper,

	"GET /api/v1/networks":                         known,
	"POST /api/v1/networks":                        operator,
	"GET /api/v1/networks/:id":                     known,
	"PATCH /api/v1/networks/:id":                   operator,
	"DELETE /api/v1/networks/:id":                  operator,
	"GET /api/v1/networks/:id/free":                known,
	"DELETE /api/v1/networks/:id/leases/:lease_id": operator,
}

// beforeAPassword is what somebody can use whose password was chosen by somebody else.
var beforeAPassword = []string{"GET /api/v1/auth/me", "POST /api/v1/auth/sign-out", "POST /api/v1/auth/password"}

func TestEveryAddressIsForWhomItShouldBe(t *testing.T) {
	t.Parallel()
	server := apptest.Start(t, func(c *config.Config) { c.Settings = map[string]string{"MEDIA_ALLOWED_CIDRS": "192.0.2.0/24"} })

	served := map[string]bool{}
	for _, route := range server.App.Routes() {
		if route.Method == http.MethodHead {
			continue // It is for whom GET is.
		}
		name := route.Method + " " + route.Path
		served[name] = true
		if _, written := addresses[name]; !written {
			t.Errorf("%s is served, and addresses in this test does not say for whom", name)
		}
	}

	// What anybody may ask for comes first. Among the others is one that has the metrics take a
	// token.
	names := slices.SortedFunc(maps.Keys(addresses), func(a, b string) int {
		return cmp.Compare(addresses[a].role, addresses[b].role)
	})
	roles := []models.Role{models.RoleViewer, models.RoleOperator, models.RoleAdmin}
	for _, name := range names {
		who := addresses[name]
		if !served[name] {
			t.Errorf("%s is in this test and is not served", name)
			continue
		}
		method, path, _ := strings.Cut(name, " ")
		path = strings.ReplaceAll(path, ":id", "4040404")
		ask := func(c *apptest.Client) int { return c.Do(method, path, nil).Status }

		if who == anybody || who == machines {
			check.True(t, name+" is for anybody", !refused(ask(server.Client())))
			check.Equal(t, name+", from where no machine may boot, may be used", !refused(ask(server.Client().From("198.51.100.7:4000"))), !who.boots)
			continue
		}
		check.Equal(t, name+", for nobody in particular", ask(server.Client()), http.StatusUnauthorized)
		for _, role := range roles {
			may := role.AtLeast(who.role)
			check.Equal(t, name+", for "+role.String()+", may be used", !refused(ask(server.As(role))), may)
			check.Equal(t, name+", for a script as "+role.String()+", may be used", !refused(ask(server.Script(role))), may && !who.inPerson)
		}

		newcomer := server.Somebody(models.RoleAdmin, func(u *models.User) { u.MustChangePassword = true })
		check.Equal(t, name+", before they have a password of their own, may be used",
			!refused(ask(server.SignedIn(newcomer))), slices.Contains(beforeAPassword, name))
	}
}

func refused(status int) bool {
	return status == http.StatusUnauthorized || status == http.StatusForbidden
}
