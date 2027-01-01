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

package search_test

import (
	"fmt"
	"testing"

	"github.com/gonetboot/netboot/app/apptest"
	"github.com/gonetboot/netboot/models"
	"github.com/gonetboot/netboot/testsupport/check"
	"github.com/gonetboot/netboot/testsupport/seed"
)

type (
	body = map[string]any
	list = []any
)

func TestWhatIsFound(t *testing.T) {
	t.Parallel()
	server := apptest.Start(t)
	viewer := server.As(models.RoleViewer)

	answers := seed.Template(t, server.DB, "web-preseed")
	debian := seed.Entry(t, server.DB, "Debian for the web", func(e *models.BootEntry) { e.Icon, e.TemplateID = "debian", &answers.ID })
	group := seed.Group(t, server.DB, "Web servers", func(g *models.Group) { g.BootEntryID = &debian.ID })
	for i := range 11 {
		seed.Machine(t, server.DB, fmt.Sprintf("web%02d", i+1), func(m *models.Machine) {
			m.GroupID = &group.ID
			m.Interfaces = []models.Interface{{
				Name: "eno1", MAC: models.MAC(fmt.Sprintf("9c:6b:00:1e:42:%02x", i+1)), Address: seed.IP(fmt.Sprint("10.20.0.", 21+i)), Primary: true,
			}}
		})
	}
	network := seed.Network(t, server.DB, "Web", "10.20.0.0/24")
	snippet := seed.Snippet(t, server.DB, "web-disk")

	got := apptest.Read[body](viewer.Survive("GET", "/api/v1/search?q=WEB", nil).Is(200))
	machines := got["machines"].(body)
	check.Equal(t, "how many machines", []any{machines["count"], len(machines["items"].(list))}, []any{11.0, 5})
	first := machines["items"].(list)[0].(body)
	check.Equal(t, "the first of them", []any{first["name"], first["system"], first["mac"], first["address"]},
		[]any{"web01", "Debian for the web", "", "10.20.0.21"})

	groups := got["groups"].(body)
	it := groups["items"].(list)[0].(body)
	check.Equal(t, "the group, with as many machines as there is room for in its picture",
		[]any{groups["count"], it["id"], it["name"], it["count"], len(it["machines"].(list))},
		[]any{1.0, float64(group.ID), "Web servers", 11.0, 9})

	one := func(of body) body { return body{"count": 1.0, "items": list{of}} }
	check.Equal(t, "the network", got["networks"], any(one(body{"id": float64(network.ID), "name": "Web", "subnet": "10.20.0.0/24"})))
	check.Equal(t, "the boot entry", got["boot_entries"], any(one(body{
		"id": float64(debian.ID), "name": "Debian for the web", "icon": "debian", "method": string(debian.Method),
	})))
	check.Equal(t, "the answer file", got["templates"], any(one(body{
		"id": float64(answers.ID), "name": "web-preseed", "format": string(answers.Format), "system": "debian",
	})))
	check.Equal(t, "the snippet", got["snippets"], any(one(body{"id": float64(snippet.ID), "name": "web-disk", "format": "any"})))

	byMAC := apptest.Read[body](viewer.Get("/api/v1/search?q=9C6B.001E.4203").Is(200))["machines"].(body)["items"].(list)
	check.Equal(t, "who has a MAC", []any{len(byMAC), byMAC[0].(body)["name"], byMAC[0].(body)["mac"]}, []any{1, "web03", "9c:6b:00:1e:42:03"})
}

func TestNothingIsFoundOfNothing(t *testing.T) {
	t.Parallel()
	server := apptest.Start(t)
	seed.Machine(t, server.DB, "web01")
	nothing := body{"count": 0.0, "items": list{}}
	for _, words := range []string{"", "?q=", "?q=%20", "?q=wbe01"} {
		check.Equal(t, "what "+words+" finds", apptest.Read[body](server.As(models.RoleViewer).Get("/api/v1/search"+words).Is(200)), body{
			"machines": nothing, "groups": nothing, "networks": nothing, "boot_entries": nothing, "templates": nothing, "snippets": nothing,
		})
	}
}
